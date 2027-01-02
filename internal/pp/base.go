// Package pp handles pretty-printing.
package pp

//go:generate go tool mockgen -typed -destination=../mocks/mock_pp.go -package=mocks . PP

// Verbosity is the type of message levels.
type Verbosity int

// Pre-defined verbosity levels. A higher level means "more verbose".
const (
	// minimumVerbosity is the internal lower bound for fully silent printers.
	minimumVerbosity Verbosity = iota - 1

	Notice // important notices
	Info   // useful additional info
)

// Pre-defined verbosity level aliases.
const (
	Quiet            Verbosity = Notice
	Verbose          Verbosity = Info
	defaultVerbosity Verbosity = Verbose
)

// PP is the abstraction of a pretty printer.
//
// A function that receives a PP reports failures it detects where they occur.
// Callers may report consequences or guidance specific to their own operation
// without repeating the diagnostic.
type PP interface {
	// IsShowing checks whether a message of a certain level will be printed.
	IsShowing(v Verbosity) bool

	// Indent returns a new pretty-printer with more indentation.
	Indent() PP

	// BlankLineIfVerbose prints a blank line at the [Verbose] level
	BlankLineIfVerbose()

	// Infof formats and prints a message at the info level.
	Infof(emoji Emoji, format string, args ...any)

	// Noticef formats and prints a message at the notice level.
	Noticef(emoji Emoji, format string, args ...any)

	// Suppress marks a message ID as seen.
	//
	// The seen-state is shared with [InfoOncef] and [NoticeOncef].
	Suppress(id ID)

	// Request increments the pending request count for a message ID.
	//
	// Request-state is independent of the once-state shared by [InfoOncef],
	// [NoticeOncef], and [Suppress].
	Request(id ID)

	// DrainRequests returns and clears the pending request count for a message ID.
	//
	// Request-state is independent of the once-state shared by [InfoOncef],
	// [NoticeOncef], and [Suppress].
	DrainRequests(id ID) uint

	// InfoOncef formats and prints an info at most once for a message ID.
	//
	// The once-state is shared with [NoticeOncef] and [Suppress].
	InfoOncef(id ID, emoji Emoji, format string, args ...any)

	// NoticeOncef formats and prints a notice at most once for a message ID.
	//
	// The once-state is shared with [InfoOncef] and [Suppress].
	NoticeOncef(id ID, emoji Emoji, format string, args ...any)
}
