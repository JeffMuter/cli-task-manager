# Bubble Tea Documentation (v1.3.10)

## Overview
Bubble Tea is a Go framework for building terminal applications based on The Elm Architecture.

## Core Architecture

### The Elm Architecture Pattern
Every Bubble Tea program follows three core methods:

1. **Init()** - Initialize and return initial commands
2. **Update(msg tea.Msg)** - Handle messages and update state
3. **View()** - Render the UI as a string

### Model
The model holds your application state:
```go
type model struct {
    choices  []string
    cursor   int
    selected map[int]struct{}
}
```

### Messages (Msg)
Messages are events that trigger updates:
- `tea.KeyMsg` - Keyboard input
- `tea.MouseMsg` - Mouse events
- `tea.WindowSizeMsg` - Terminal resize
- Custom messages via Commands

### Commands (Cmd)
Commands are functions that return messages asynchronously:
```go
func (m model) Init() tea.Cmd {
    return tea.Batch(cmd1, cmd2) // Run multiple commands
}
```

Common command patterns:
- `tea.Quit` - Exit the program
- `tea.Batch()` - Run multiple commands
- `tea.Sequence()` - Run commands in order
- `tea.Tick()` - Time-based updates

### View
Returns a string representation of your UI:
```go
func (m model) View() string {
    s := "What should we buy?\n\n"
    for i, choice := range m.choices {
        cursor := " "
        if m.cursor == i {
            cursor = ">"
        }
        checked := " "
        if _, ok := m.selected[i]; ok {
            checked = "x"
        }
        s += fmt.Sprintf("%s [%s] %s\n", cursor, checked, choice)
    }
    s += "\nPress q to quit.\n"
    return s
}
```

## Program Creation

### Basic Usage
```go
p := tea.NewProgram(initialModel)
if _, err := p.Run(); err != nil {
    fmt.Printf("Error: %v", err)
    os.Exit(1)
}
```

### Program Options
- `tea.WithAltScreen()` - Use alternate screen buffer
- `tea.WithMouseCellMotion()` - Enable mouse support
- `tea.WithMouseAllMotion()` - Track all mouse movement
- `tea.WithoutSignalHandler()` - Disable signal handling
- `tea.WithFilter()` - Filter incoming messages

## Key Handling

### KeyMsg
```go
switch msg := msg.(type) {
case tea.KeyMsg:
    switch msg.String() {
    case "q", "ctrl+c":
        return m, tea.Quit
    case "up", "k":
        m.cursor--
    case "down", "j":
        m.cursor++
    case "enter", " ":
        // Toggle selection
        if _, ok := m.selected[m.cursor]; ok {
            delete(m.selected, m.cursor)
        } else {
            m.selected[m.cursor] = struct{}{}
        }
    }
}
```

## Common Patterns

### Window Size Handling
```go
case tea.WindowSizeMsg:
    m.width = msg.Width
    m.height = msg.Height
```

### Tick-based Updates
```go
type tickMsg time.Time

func tickCmd() tea.Cmd {
    return tea.Tick(time.Second, func(t time.Time) tea.Msg {
        return tickMsg(t)
    })
}
```

### External Commands
```go
func checkServerCmd() tea.Msg {
    return tea.ExecProcess(exec.Command("ping", "example.com"), func(err error) tea.Msg {
        return serverStatusMsg{err == nil}
    })
}
```

## Companion Libraries

### Bubbles
Pre-built components: textinput, textarea, spinner, progress, table, list, viewport, paginator, help, key, cursor, stopwatch, timer, filepicker

### Lip Gloss
Styling and layout:
```go
import "github.com/charmbracelet/lipgloss"

style := lipgloss.NewStyle().
    Bold(true).
    Foreground(lipgloss.Color("#FAFAFA")).
    Background(lipgloss.Color("#7D56F4")).
    PaddingTop(2).
    PaddingLeft(4)
```

## Debugging
- Use log files: `f, _ := tea.LogToFile("debug.log", "debug")`
- Compatible with Delve debugger

## Version Info
Current version: v1.3.10
License: MIT
Part of Charm ecosystem (charm.sh)
