package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Messages
type tickMsg time.Time

// Preset defines a timer preset
type Preset struct {
	Name     string
	Duration int    // seconds
	Emoji    string
	Message  string
}

// Available presets
var Presets = []Preset{
	{Name: "Quick Focus", Duration: 300, Emoji: "⚡", Message: "Quick focus complete!"},
	{Name: "Pomodoro", Duration: 1500, Emoji: "🍅", Message: "Pomodoro session complete!"},
	{Name: "Short Break", Duration: 300, Emoji: "☕", Message: "Break time over!"},
	{Name: "Long Break", Duration: 900, Emoji: "🌙", Message: "Long break complete!"},
	{Name: "Deep Work", Duration: 3600, Emoji: "🧠", Message: "Deep work session done!"},
	{Name: "Custom", Duration: 0, Emoji: "⚙️", Message: "Custom timer complete!"},
}

// Spinner frames
var spinnerFrames = []string{"◐", "◓", "◑", "◒"}

// Sound configs
var SoundLibrary = map[string]SoundConfig{
	"glass":  {Path: "/System/Library/Sounds/Glass.aiff", Repeat: 3},
	"hero":   {Path: "/System/Library/Sounds/Hero.aiff", Repeat: 3},
	"bottle": {Path: "/System/Library/Sounds/Bottle.aiff", Repeat: 3},
	"pop":    {Path: "/System/Library/Sounds/Pop.aiff", Repeat: 3},
}

type SoundConfig struct {
	Path   string
	Repeat int
}

// Model holds the state
type model struct {
	// Menu state
	inMenu       bool
	selectedIdx  int
	soundIdx     int
	themeIdx     int
	
	// Custom timer input
	inCustomInput bool
	customInput   string
	
	// Timer state
	remaining    int
	total        int
	running      bool
	frame        int
	now          time.Time
	preset       *Preset
	sound        SoundConfig
}

func initialModel() model {
	return model{
		inMenu:        true,
		selectedIdx:   0,
		soundIdx:      0,
		themeIdx:      0,
		inCustomInput: false,
		customInput:   "",
		now:           time.Now(),
		sound:         SoundLibrary["glass"],
	}
}

func (m model) Init() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		t := time.Time(msg)
		m.now = t

		if m.inMenu {
			return m, tea.Tick(time.Second, func(t time.Time) tea.Msg {
				return tickMsg(t)
			})
		}

		// Timer logic
		if m.remaining <= 0 {
			return m, nil
		}

		if len(spinnerFrames) > 0 {
			m.frame = (m.frame + 1) % len(spinnerFrames)
		}

		if !m.running {
			return m, tea.Tick(time.Second, func(t time.Time) tea.Msg {
				return tickMsg(t)
			})
		}

		if m.remaining > 0 {
			m.remaining--
		}

		if m.remaining <= 0 {
			m.running = false
			playSound(m.sound)
			return m, nil
		}

		return m, tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return tickMsg(t)
		})

	case tea.KeyMsg:
		if m.inCustomInput {
			return m.handleCustomInputKeys(msg)
		}
		if m.inMenu {
			return m.handleMenuKeys(msg)
		}
		return m.handleTimerKeys(msg)
	}

	return m, nil
}

func (m model) handleMenuKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.selectedIdx > 0 {
			m.selectedIdx--
		}
	case "down", "j":
		if m.selectedIdx < len(Presets)-1 {
			m.selectedIdx++
		}
	case "left", "h":
		if m.soundIdx > 0 {
			m.soundIdx--
		} else {
			m.soundIdx = 3
		}
		m.sound = getSoundByIndex(m.soundIdx)
	case "right", "l":
		if m.soundIdx < 3 {
			m.soundIdx++
		} else {
			m.soundIdx = 0
		}
		m.sound = getSoundByIndex(m.soundIdx)
	case "t":
		m.themeIdx = (m.themeIdx + 1) % 2
		if m.themeIdx == 0 {
			CurrentTheme = CosmoTheme
		} else {
			CurrentTheme = RetroTheme
		}
	case "enter", " ":
		// Check if Custom is selected
		if Presets[m.selectedIdx].Name == "Custom" {
			m.inCustomInput = true
			m.customInput = ""
			return m, nil
		}
		// Start the selected preset
		m.preset = &Presets[m.selectedIdx]
		m.total = m.preset.Duration
		m.remaining = m.preset.Duration
		m.running = true
		m.inMenu = false
	}
	return m, nil
}

func (m model) handleCustomInputKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.inCustomInput = false
		m.customInput = ""
		return m, nil
	case "enter":
		if m.customInput == "" {
			return m, nil
		}
		// Parse the input (support both "5" for minutes and "5:30" for mm:ss)
		duration := parseCustomDuration(m.customInput)
		if duration > 0 {
			customPreset := Preset{
				Name:     fmt.Sprintf("Custom (%s)", m.customInput),
				Duration: duration,
				Emoji:    "⚙️",
				Message:  "Custom timer complete!",
			}
			m.preset = &customPreset
			m.total = duration
			m.remaining = duration
			m.running = true
			m.inMenu = false
			m.inCustomInput = false
			m.customInput = ""
		}
		return m, nil
	case "backspace":
		if len(m.customInput) > 0 {
			m.customInput = m.customInput[:len(m.customInput)-1]
		}
	default:
		// Only allow numbers and colon
		key := msg.String()
		if len(key) == 1 {
			if (key >= "0" && key <= "9") || key == ":" {
				if len(m.customInput) < 10 { // Limit input length
					m.customInput += key
				}
			}
		}
	}
	return m, nil
}

func parseCustomDuration(input string) int {
	input = strings.TrimSpace(input)
	if input == "" {
		return 0
	}

	// Check if it contains ":"
	if strings.Contains(input, ":") {
		parts := strings.SplitN(input, ":", 2)
		if len(parts) != 2 {
			return 0
		}
		
		mins := 0
		secs := 0
		
		if parts[0] != "" {
			var err error
			mins, err = strconv.Atoi(parts[0])
			if err != nil || mins < 0 {
				return 0
			}
		}
		
		if parts[1] != "" {
			var err error
			secs, err = strconv.Atoi(parts[1])
			if err != nil || secs < 0 || secs >= 60 {
				return 0
			}
		}
		
		return mins*60 + secs
	}

	// Just minutes
	mins, err := strconv.Atoi(input)
	if err != nil || mins <= 0 {
		return 0
	}
	
	return mins * 60
}

func (m model) handleTimerKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "b":
		// Back to menu
		m.inMenu = true
		m.running = false
		m.remaining = 0
		return m, nil
	case " ":
		if m.remaining > 0 {
			m.running = !m.running
		}
	case "r":
		if m.remaining <= 0 {
			m.remaining = m.total
			m.running = true
		}
	}
	return m, nil
}

func getSoundByIndex(idx int) SoundConfig {
	sounds := []string{"glass", "hero", "bottle", "pop"}
	return SoundLibrary[sounds[idx]]
}

func getSoundName(idx int) string {
	sounds := []string{"Glass 🔔", "Hero 🎺", "Bottle 🍾", "Pop 💥"}
	return sounds[idx]
}

func (m model) View() string {
	if m.inCustomInput {
		return m.renderCustomInput()
	}
	if m.inMenu {
		return m.renderMenu()
	}
	return m.renderTimer()
}

func (m model) renderMenu() string {
	var b strings.Builder
	currentTime := m.now.Format("15:04:05")
	
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  %s╔═══════════════════════════════════════════════════════╗%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Title
	title := fmt.Sprintf("     %s✨ CosmoTimer - Select Your Preset ✨%s",
		CurrentTheme.TitleColor, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, title, CurrentTheme.BorderColor, colorReset))
	
	// Current time
	timeStr := fmt.Sprintf("               %s🕐 %s%s",
		CurrentTheme.TimeColor, currentTime, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, timeStr, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Presets
	for i, preset := range Presets {
		cursor := "  "
		if i == m.selectedIdx {
			cursor = fmt.Sprintf("%s▶%s", CurrentTheme.AnimationColor, colorReset)
		}
		
		timeStr := ""
		if preset.Duration > 0 {
			mins := preset.Duration / 60
			timeStr = fmt.Sprintf("%dm", mins)
			if mins >= 60 {
				hours := mins / 60
				remainMins := mins % 60
				if remainMins > 0 {
					timeStr = fmt.Sprintf("%dh %dm", hours, remainMins)
				} else {
					timeStr = fmt.Sprintf("%dh", hours)
				}
			}
		} else {
			timeStr = "Enter time"
		}
		
		line := fmt.Sprintf("     %s %s %s%-20s %s[%s]%s",
			cursor, preset.Emoji, CurrentTheme.LabelColor, preset.Name, colorReset,
			timeStr, colorReset)
		
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, line, CurrentTheme.BorderColor, colorReset))
	}
	
	b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Sound selection
	soundLine := fmt.Sprintf("     %s🔊 Sound:%s %s",
		CurrentTheme.LabelColor, colorReset, getSoundName(m.soundIdx))
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, soundLine, CurrentTheme.BorderColor, colorReset))
	
	// Theme selection
	themeName := "Cosmo"
	if m.themeIdx == 1 {
		themeName = "Retro"
	}
	themeLine := fmt.Sprintf("     %s🎨 Theme:%s %s",
		CurrentTheme.LabelColor, colorReset, themeName)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, themeLine, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Controls
	controls := []string{
		"     ↑/↓: Select   ←/→: Sound   T: Theme   Enter: Start",
		"     Q: Quit",
	}
	for _, ctrl := range controls {
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, ctrl, CurrentTheme.BorderColor, colorReset))
	}
	
	b.WriteString(fmt.Sprintf("  %s╚═══════════════════════════════════════════════════════╝%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	return b.String()
}

func (m model) renderCustomInput() string {
	var b strings.Builder
	
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  %s╔═══════════════════════════════════════════════════════╗%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Title
	title := fmt.Sprintf("           %s⚙️  Custom Timer Duration ⚙️%s",
		CurrentTheme.TitleColor, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, title, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Instructions
	instr := "        Enter duration (5 for 5min or 5:30 for 5m30s):"
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, instr, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Input box
	inputDisplay := m.customInput
	if inputDisplay == "" {
		inputDisplay = " "
	}
	inputLine := fmt.Sprintf("                  %s[ %s ]%s",
		CurrentTheme.BarColor, inputDisplay, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, inputLine, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Examples
	examples := "           %sExamples: 5, 10, 25, 1:30, 90:00%s"
	exampleLine := fmt.Sprintf(examples, CurrentTheme.LabelColor, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, exampleLine, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Controls
	controls := []string{
		"              Enter: Start   Esc: Cancel",
	}
	for _, ctrl := range controls {
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, ctrl, CurrentTheme.BorderColor, colorReset))
	}
	
	b.WriteString(fmt.Sprintf("  %s╚═══════════════════════════════════════════════════════╝%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	return b.String()
}

func (m model) renderTimer() string {
	var b strings.Builder
	currentTime := m.now.Format("15:04:05")
	
	if m.total <= 0 {
		m.total = 1
	}
	
	b.WriteString("\n")
	b.WriteString(fmt.Sprintf("  %s╔═══════════════════════════════════════════════════════╗%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Timer complete
	if m.remaining <= 0 {
		title := fmt.Sprintf("     %s%s %s%s",
			CurrentTheme.TimeUpColor, m.preset.Emoji, m.preset.Message, colorReset)
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, title, CurrentTheme.BorderColor, colorReset))
		
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
		
		doneMsg := fmt.Sprintf("              %s✨ Time's Up! ✨%s", CurrentTheme.TimeUpColor, colorReset)
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, doneMsg, CurrentTheme.BorderColor, colorReset))
		
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
		
		b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
			CurrentTheme.BorderColor, colorReset))
		
		controls := "          R: Restart   B: Back to Menu   Q: Quit"
		b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
			CurrentTheme.BorderColor, colorReset, controls, CurrentTheme.BorderColor, colorReset))
		
		b.WriteString(fmt.Sprintf("  %s╚═══════════════════════════════════════════════════════╝%s\n",
			CurrentTheme.BorderColor, colorReset))
		
		return b.String()
	}
	
	// Timer running/paused
	spinChar := ""
	if len(spinnerFrames) > 0 {
		spinChar = spinnerFrames[m.frame]
	}
	
	title := fmt.Sprintf("     %s%s%s %s%s %s%s",
		CurrentTheme.AnimationColor, spinChar, colorReset,
		m.preset.Emoji, CurrentTheme.TitleColor, m.preset.Name, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, title, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Time display
	mins := m.remaining / 60
	secs := m.remaining % 60
	timeDisplay := fmt.Sprintf("                   %s%02d:%02d%s",
		CurrentTheme.TimeColor, mins, secs, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, timeDisplay, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Progress bar
	elapsed := m.total - m.remaining
	percent := float64(elapsed) / float64(m.total)
	barWidth := 40
	filled := int(percent * float64(barWidth))
	if filled > barWidth {
		filled = barWidth
	}
	
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
	barLine := fmt.Sprintf("        %s[%s]%s %3.0f%%",
		CurrentTheme.BarColor, bar, colorReset, percent*100)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, barLine, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, "", CurrentTheme.BorderColor, colorReset))
	
	// Status
	statusText := "Paused"
	statusColor := CurrentTheme.StatusPaused
	if m.running {
		statusText = "Running"
		statusColor = CurrentTheme.StatusRunning
	}
	
	statusLine := fmt.Sprintf("        %sStatus:%s %s%s%s  |  %s🕐 %s%s",
		CurrentTheme.LabelColor, colorReset,
		statusColor, statusText, colorReset,
		CurrentTheme.TimeColor, currentTime, colorReset)
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, statusLine, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s╠═══════════════════════════════════════════════════════╣%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	// Controls
	controls := "        Space: Pause/Resume   B: Menu   Q: Quit"
	b.WriteString(fmt.Sprintf("  %s║%s%-55s%s║%s\n",
		CurrentTheme.BorderColor, colorReset, controls, CurrentTheme.BorderColor, colorReset))
	
	b.WriteString(fmt.Sprintf("  %s╚═══════════════════════════════════════════════════════╝%s\n",
		CurrentTheme.BorderColor, colorReset))
	
	return b.String()
}

func playSound(cfg SoundConfig) {
	go func() {
		for i := 0; i < cfg.Repeat; i++ {
			_ = exec.Command("afplay", cfg.Path).Run()
			time.Sleep(300 * time.Millisecond)
		}
	}()
}

// Theme definitions
const (
	colorReset   = "\033[0m"
	colorRed     = "\033[31m"
	colorGreen   = "\033[32m"
	colorYellow  = "\033[33m"
	colorBlue    = "\033[34m"
	colorMagenta = "\033[35m"
	colorCyan    = "\033[36m"
)

type Theme struct {
	TitleColor     string
	BarColor       string
	StatusRunning  string
	StatusPaused   string
	TimeUpColor    string
	LabelColor     string
	BorderColor    string
	AnimationColor string
	TimeColor      string
}

var CosmoTheme = Theme{
	TitleColor:     colorCyan,
	BarColor:       colorGreen,
	StatusRunning:  colorGreen,
	StatusPaused:   colorYellow,
	TimeUpColor:    colorRed,
	LabelColor:     colorCyan,
	BorderColor:    colorMagenta,
	AnimationColor: colorYellow,
	TimeColor:      colorBlue,
}

var RetroTheme = Theme{
	TitleColor:     colorGreen,
	BarColor:       colorYellow,
	StatusRunning:  colorGreen,
	StatusPaused:   colorMagenta,
	TimeUpColor:    colorRed,
	LabelColor:     colorYellow,
	BorderColor:    colorGreen,
	AnimationColor: colorCyan,
	TimeColor:      colorYellow,
}

var CurrentTheme = CosmoTheme

func main() {
	p := tea.NewProgram(initialModel())
	if err := p.Start(); err != nil {
		fmt.Println("Error running program:", err)
		os.Exit(1)
	}
}
