# Lipgloss Documentation (v1.1.0)

## Overview
Lip Gloss is a styling library for terminal output, used with Bubble Tea for beautiful TUIs.

## Basic Usage

### Creating Styles
```go
import "github.com/charmbracelet/lipgloss"

var style = lipgloss.NewStyle().
    Bold(true).
    Foreground(lipgloss.Color("#FAFAFA")).
    Background(lipgloss.Color("#7D56F4")).
    Padding(1, 2)

fmt.Println(style.Render("Hello, World!"))
```

## Style Properties

### Colors
```go
.Foreground(lipgloss.Color("#FAFAFA"))
.Background(lipgloss.Color("#7D56F4"))
.BorderForeground(lipgloss.Color("#FF00FF"))
```

Color types:
- `lipgloss.Color("#HEX")`
- `lipgloss.AdaptiveColor{Light: "#000", Dark: "#FFF"}`
- `lipgloss.CompleteColor{TrueColor: "#HEX", ANSI256: "123", ANSI: "5"}`

### Text Formatting
```go
.Bold(true)
.Italic(true)
.Underline(true)
.Strikethrough(true)
.Blink(true)
.Faint(true)
```

### Spacing
```go
.Padding(1, 2, 3, 4)      // top, right, bottom, left
.PaddingTop(1)
.PaddingRight(2)
.PaddingBottom(3)
.PaddingLeft(4)
.Margin(1, 2, 3, 4)       // top, right, bottom, left
.MarginTop(1)
```

### Dimensions
```go
.Width(80)
.Height(20)
.MaxWidth(100)
.MaxHeight(50)
```

### Alignment
```go
.Align(lipgloss.Left)     // Left, Center, Right
.AlignHorizontal(lipgloss.Center)
.AlignVertical(lipgloss.Middle)  // Top, Middle, Bottom
```

### Borders
```go
.Border(lipgloss.RoundedBorder())
.BorderTop(true)
.BorderRight(true)
.BorderBottom(true)
.BorderLeft(true)
.BorderForeground(lipgloss.Color("#FF00FF"))
```

Border styles:
- `lipgloss.NormalBorder()`
- `lipgloss.RoundedBorder()`
- `lipgloss.BlockBorder()`
- `lipgloss.OuterHalfBlockBorder()`
- `lipgloss.InnerHalfBlockBorder()`
- `lipgloss.ThickBorder()`
- `lipgloss.DoubleBorder()`
- `lipgloss.HiddenBorder()`

## Layout Functions

### JoinHorizontal
```go
lipgloss.JoinHorizontal(lipgloss.Top, str1, str2, str3)
// Positions: Top, Center, Bottom
```

### JoinVertical
```go
lipgloss.JoinVertical(lipgloss.Left, str1, str2, str3)
// Positions: Left, Center, Right
```

### PlaceHorizontal
```go
lipgloss.PlaceHorizontal(width, lipgloss.Center, str)
```

### PlaceVertical
```go
lipgloss.PlaceVertical(height, lipgloss.Middle, str)
```

## Utility Functions

### Width & Height
```go
lipgloss.Width(str)   // Get rendered width
lipgloss.Height(str)  // Get rendered height
```

### Whitespace
```go
lipgloss.NewStyle().
    Inline(true)           // Don't add newlines
    UnsetWidth()          // Remove width constraint
    UnsetHeight()         // Remove height constraint
```

## Advanced Patterns

### Conditional Styling
```go
style := lipgloss.NewStyle()
if selected {
    style = style.Foreground(lipgloss.Color("#FF00FF"))
}
```

### Style Inheritance
```go
baseStyle := lipgloss.NewStyle().Padding(1)
highlightStyle := baseStyle.Foreground(lipgloss.Color("#FF00FF"))
```

### Adaptive Colors
```go
var adaptiveStyle = lipgloss.NewStyle().
    Foreground(lipgloss.AdaptiveColor{
        Light: "#000000",
        Dark: "#FFFFFF",
    })
```

## Common Patterns

### Box with Border
```go
box := lipgloss.NewStyle().
    Border(lipgloss.RoundedBorder()).
    BorderForeground(lipgloss.Color("#874BFD")).
    Padding(1, 2).
    Render("Content")
```

### Centered Text
```go
centered := lipgloss.NewStyle().
    Width(80).
    Align(lipgloss.Center).
    Render("Centered Text")
```

### Two-Column Layout
```go
left := lipgloss.NewStyle().Width(40).Render("Left")
right := lipgloss.NewStyle().Width(40).Render("Right")
layout := lipgloss.JoinHorizontal(lipgloss.Top, left, right)
```

## Version Info
Current version: v1.1.0
