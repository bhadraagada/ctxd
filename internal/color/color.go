// Package color provides ANSI color output for the CLI.
package color

import (
	"fmt"
	"os"
	"runtime"
	"strings"
)

// ANSI color codes
const (
	Reset     = "\033[0m"
	Bold      = "\033[1m"
	Dim       = "\033[2m"
	Italic    = "\033[3m"
	Underline = "\033[4m"

	Black   = "\033[30m"
	Red     = "\033[31m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Blue    = "\033[34m"
	Magenta = "\033[35m"
	Cyan    = "\033[36m"
	White   = "\033[37m"

	BrightBlack   = "\033[90m"
	BrightRed     = "\033[91m"
	BrightGreen   = "\033[92m"
	BrightYellow  = "\033[93m"
	BrightBlue    = "\033[94m"
	BrightMagenta = "\033[95m"
	BrightCyan    = "\033[96m"
	BrightWhite   = "\033[97m"

	BgBlack   = "\033[40m"
	BgRed     = "\033[41m"
	BgGreen   = "\033[42m"
	BgYellow  = "\033[43m"
	BgBlue    = "\033[44m"
	BgMagenta = "\033[45m"
	BgCyan    = "\033[46m"
	BgWhite   = "\033[47m"
)

var enabled = true

func init() {
	// Disable colors if NO_COLOR env is set or not a TTY
	if os.Getenv("NO_COLOR") != "" {
		enabled = false
		return
	}

	// Check if stdout is a terminal
	if fi, err := os.Stdout.Stat(); err == nil {
		if (fi.Mode() & os.ModeCharDevice) == 0 {
			enabled = false
			return
		}
	}

	// Windows needs special handling for older terminals
	if runtime.GOOS == "windows" {
		// Modern Windows 10+ supports ANSI, keep enabled
		// For older Windows, user can set NO_COLOR=1
	}
}

// Enabled returns whether colors are enabled.
func Enabled() bool {
	return enabled
}

// SetEnabled enables or disables colors.
func SetEnabled(e bool) {
	enabled = e
}

// wrap wraps text with a color code.
func wrap(color, text string) string {
	if !enabled {
		return text
	}
	return color + text + Reset
}

// Style helpers

func BoldText(text string) string      { return wrap(Bold, text) }
func DimText(text string) string       { return wrap(Dim, text) }
func ItalicText(text string) string    { return wrap(Italic, text) }
func UnderlineText(text string) string { return wrap(Underline, text) }

func BlackText(text string) string   { return wrap(Black, text) }
func RedText(text string) string     { return wrap(Red, text) }
func GreenText(text string) string   { return wrap(Green, text) }
func YellowText(text string) string  { return wrap(Yellow, text) }
func BlueText(text string) string    { return wrap(Blue, text) }
func MagentaText(text string) string { return wrap(Magenta, text) }
func CyanText(text string) string    { return wrap(Cyan, text) }
func WhiteText(text string) string   { return wrap(White, text) }

func BrightBlackText(text string) string   { return wrap(BrightBlack, text) }
func BrightRedText(text string) string     { return wrap(BrightRed, text) }
func BrightGreenText(text string) string   { return wrap(BrightGreen, text) }
func BrightYellowText(text string) string  { return wrap(BrightYellow, text) }
func BrightBlueText(text string) string    { return wrap(BrightBlue, text) }
func BrightMagentaText(text string) string { return wrap(BrightMagenta, text) }
func BrightCyanText(text string) string    { return wrap(BrightCyan, text) }
func BrightWhiteText(text string) string   { return wrap(BrightWhite, text) }

// Semantic helpers

func Success(text string) string   { return GreenText(text) }
func Error(text string) string     { return RedText(text) }
func Warning(text string) string   { return YellowText(text) }
func Info(text string) string      { return CyanText(text) }
func Muted(text string) string     { return DimText(text) }
func Highlight(text string) string { return BoldText(text) }

// SuccessIcon returns a green checkmark.
func SuccessIcon() string {
	if runtime.GOOS == "windows" {
		return Success("[OK]")
	}
	return Success("✓")
}

// ErrorIcon returns a red X.
func ErrorIcon() string {
	if runtime.GOOS == "windows" {
		return Error("[X]")
	}
	return Error("✗")
}

// WarningIcon returns a yellow warning sign.
func WarningIcon() string {
	if runtime.GOOS == "windows" {
		return Warning("[!]")
	}
	return Warning("⚠")
}

// InfoIcon returns a blue info sign.
func InfoIcon() string {
	if runtime.GOOS == "windows" {
		return Info("[i]")
	}
	return Info("ℹ")
}

// Spinner characters for progress indication
var spinnerChars = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// SpinnerChar returns a spinner character for the given frame.
func SpinnerChar(frame int) string {
	if runtime.GOOS == "windows" {
		chars := []string{"|", "/", "-", "\\"}
		return chars[frame%len(chars)]
	}
	return spinnerChars[frame%len(spinnerChars)]
}

// Table helpers

// TableHeader formats a table header row.
func TableHeader(columns ...string) string {
	if !enabled {
		return strings.Join(columns, "\t")
	}
	var parts []string
	for _, col := range columns {
		parts = append(parts, Bold+col+Reset)
	}
	return strings.Join(parts, "\t")
}

// FormatID formats an ID with consistent styling.
func FormatID(id string) string {
	if len(id) > 8 {
		id = id[:8]
	}
	return MagentaText(id)
}

// FormatScope formats a scope with consistent styling.
func FormatScope(scope string) string {
	return CyanText(scope)
}

// FormatType formats a memory type with consistent styling.
func FormatType(t string) string {
	switch t {
	case "preference":
		return BlueText(t)
	case "project":
		return GreenText(t)
	case "rule":
		return YellowText(t)
	case "fact":
		return CyanText(t)
	case "trap":
		return RedText(t)
	case "snippet":
		return MagentaText(t)
	case "session":
		return DimText(t)
	default:
		return t
	}
}

// FormatStatus formats a status with consistent styling.
func FormatStatus(status string) string {
	switch status {
	case "pending":
		return YellowText(status)
	case "approved":
		return GreenText(status)
	case "rejected":
		return RedText(status)
	case "running":
		return CyanText(status)
	case "stopped":
		return DimText(status)
	default:
		return status
	}
}

// Printf prints formatted colored output.
func Printf(format string, args ...interface{}) {
	fmt.Printf(format, args...)
}

// Println prints colored output with a newline.
func Println(text string) {
	fmt.Println(text)
}

// Successf prints a success message.
func Successf(format string, args ...interface{}) {
	fmt.Printf("%s %s\n", SuccessIcon(), fmt.Sprintf(format, args...))
}

// Errorf prints an error message.
func Errorf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "%s %s\n", ErrorIcon(), fmt.Sprintf(format, args...))
}

// Warningf prints a warning message.
func Warningf(format string, args ...interface{}) {
	fmt.Printf("%s %s\n", WarningIcon(), fmt.Sprintf(format, args...))
}

// Infof prints an info message.
func Infof(format string, args ...interface{}) {
	fmt.Printf("%s %s\n", InfoIcon(), fmt.Sprintf(format, args...))
}
