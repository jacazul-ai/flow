package config

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"

	"github.com/jacazul-ai/flow/internal/uuiddisplay"
	"github.com/jessevdk/go-flags"
)

var ErrVersionRequired = errors.New("version required")

// Canonical runtime inputs read by standalone callers and documented for
// launchers. The flags with the same meaning are declared on AppOptions.
const (
	EnvProject     = "JACAZUL_PROJECT"
	EnvHome        = "JACAZUL_HOME"
	EnvSession     = "JACAZUL_SESSION"
	EnvUUIDDisplay = "JACAZUL_FLOW_UUID_DISPLAY"

	// DefaultHomeDir is the runtime home directory below the user's home.
	DefaultHomeDir = ".jacazul"
	// DefaultScope is the project and session used when none is resolved.
	DefaultScope = "global"
)

// Database locations derived under the runtime home. The legacy pair belongs
// to the releases that shipped before the engine was renamed to flow.
const (
	databaseDirectory       = "flow"
	databaseFile            = "flow.sqlite3"
	legacyDatabaseDirectory = "jaflow"
	legacyDatabaseFile      = "jaflow.sqlite3"
)

// ErrHomeRequired reports that default paths cannot be derived without a runtime home.
var ErrHomeRequired = errors.New("runtime home is required\nACTION: Set JACAZUL_HOME, pass --home, or provide Home to flow.Run.")

type AppOptions struct {
	Verbose      bool             `short:"v" long:"verbose" description:"Enable verbose mode"`
	Version      bool             `short:"V" long:"version" description:"Show version"`
	ProjectID    string           `long:"project" description:"Project identity"`
	TaskData     string           `long:"taskdata" description:"Legacy Taskwarrior data directory"`
	TaskBinary   string           `long:"task-binary" description:"Explicit Taskwarrior executable for migrations"`
	DatabasePath string           `long:"database-path" description:"Project SQLite database path"`
	SessionID    string           `long:"session" description:"Workflow session identity"`
	Home         string           `long:"home" description:"Runtime home directory"`
	UUIDDisplay  *string          `long:"uuid-display" value-name:"MODE" description:"UUID display: short (default) or full"`
	DisplayMode  uuiddisplay.Mode `no-flag:"true"`

	// LegacyDatabasePath is the pre-rename location migrated on first open.
	// It is derived only when the database path itself was derived.
	LegacyDatabasePath string `no-flag:"true"`

	// Ctx is the invocation context. go-flags fixes Execute to
	// (args []string) error, so there is no parameter to thread it through;
	// AppOptions is the per-invocation handoff that carries it instead.
	Ctx context.Context `no-flag:"true"`
	// Runtime is the caller-resolved context used when a flag is not supplied.
	Runtime Runtime `no-flag:"true"`
	// Stdout and Stderr receive command output.
	Stdout io.Writer `no-flag:"true"`
	Stderr io.Writer `no-flag:"true"`
}

// ValueOptions returns the long names of the global options that take a value.
// They are read from AppOptions, so a new option cannot be missed.
func ValueOptions() []string {
	var names []string
	options := reflect.TypeFor[AppOptions]()
	for index := range options.NumField() {
		field := options.Field(index)
		if name := field.Tag.Get("long"); name != "" && field.Type.Kind() != reflect.Bool {
			names = append(names, name)
		}
	}
	return names
}

// Runtime is the invocation context resolved by the caller, never read from
// the process environment inside the engine.
type Runtime struct {
	ProjectID    string
	SessionID    string
	DatabasePath string
	TaskBinary   string
	Home         string
	// Format is the default output format for report commands. A report
	// command's --format flag wins over it.
	Format string
	// UUIDDisplay is the caller-resolved default UUID display mode.
	UUIDDisplay string

	ProjectSource  string
	SessionSource  string
	DatabaseSource string
	HomeSource     string
	TaskDataSource string
	FormatSource   string
	Version        string
}

type AppOptionsAware interface {
	SetAppOptions(opts *AppOptions)
}

type AppOptionsFunc func(opts *AppOptions) error

func WithAppOptions(opts *AppOptions, fns ...AppOptionsFunc) func(
	cmd flags.Commander, args []string) error {
	return func(cmd flags.Commander, args []string) error {
		if opts.Version {
			return ErrVersionRequired
		}
		if err := Resolve(opts); err != nil {
			return err
		}

		if len(fns) > 0 {
			for _, fn := range fns {
				if err := fn(opts); err != nil {
					return err
				}
			}
		}

		if aware, ok := cmd.(AppOptionsAware); ok == true {
			aware.SetAppOptions(opts)
		}
		return cmd.Execute(args)
	}
}

// Resolve fills project-scoped options from flags first, then the runtime context.
func Resolve(opts *AppOptions) error {
	if opts.TaskBinary == "" {
		opts.TaskBinary = opts.Runtime.TaskBinary
	}
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}
	if opts.ProjectID != "" {
		opts.Runtime.ProjectSource = "flag"
	} else {
		opts.ProjectID = opts.Runtime.ProjectID
		if opts.ProjectID == "" {
			opts.ProjectID = DefaultScope
			opts.Runtime.ProjectSource = "default"
		} else if opts.Runtime.ProjectSource == "" {
			opts.Runtime.ProjectSource = "runtime"
		}
	}
	if opts.SessionID != "" {
		opts.Runtime.SessionSource = "flag"
	} else {
		opts.SessionID = opts.Runtime.SessionID
		if opts.SessionID == "" {
			opts.SessionID = DefaultScope
			opts.Runtime.SessionSource = "default"
		} else if opts.Runtime.SessionSource == "" {
			opts.Runtime.SessionSource = "runtime"
		}
	}
	if opts.DatabasePath != "" {
		opts.Runtime.DatabaseSource = "flag"
	} else {
		opts.DatabasePath = opts.Runtime.DatabasePath
		if opts.DatabasePath != "" {
			if opts.Runtime.DatabaseSource == "" {
				opts.Runtime.DatabaseSource = "runtime"
			}
		}
	}
	if opts.TaskData != "" && opts.DatabasePath != "" {
		opts.Runtime.TaskDataSource = "flag"
		if opts.Home != "" {
			opts.Runtime.HomeSource = "flag"
		} else {
			opts.Home = opts.Runtime.Home
			if opts.Home != "" && opts.Runtime.HomeSource == "" {
				opts.Runtime.HomeSource = "runtime"
			}
		}
		if opts.Runtime.FormatSource == "" {
			if opts.Runtime.Format == "" {
				opts.Runtime.FormatSource = "default"
			} else {
				opts.Runtime.FormatSource = "runtime"
			}
		}
		return nil
	}

	if opts.Home != "" {
		opts.Runtime.HomeSource = "flag"
	} else {
		opts.Home = opts.Runtime.Home
		if opts.Home != "" {
			if opts.Runtime.HomeSource == "" {
				opts.Runtime.HomeSource = "runtime"
			}
		}
	}
	if opts.Home == "" {
		return ErrHomeRequired
	}
	if opts.TaskData != "" {
		opts.Runtime.TaskDataSource = "flag"
	} else {
		opts.TaskData = filepath.Join(opts.Home, ".task", opts.ProjectID)
		opts.Runtime.TaskDataSource = "default"
	}
	if opts.DatabasePath == "" {
		opts.DatabasePath = filepath.Join(
			opts.Home,
			databaseDirectory,
			opts.ProjectID,
			databaseFile,
		)
		opts.Runtime.DatabaseSource = "default"
		opts.LegacyDatabasePath = filepath.Join(
			opts.Home,
			legacyDatabaseDirectory,
			opts.ProjectID,
			legacyDatabaseFile,
		)
	}
	if opts.Runtime.FormatSource == "" {
		if opts.Runtime.Format == "" {
			opts.Runtime.FormatSource = "default"
		} else {
			opts.Runtime.FormatSource = "runtime"
		}
	}
	return nil
}

// ResolveUUIDDisplay sets DisplayMode from an explicit CLI value first, then the
// caller's resolved runtime default, and finally the built-in short mode. It is
// apart from Resolve because only commands that read tasks need the value: a
// bad one must not stop the help, init, or a migration.
func ResolveUUIDDisplay(opts *AppOptions) error {
	value := opts.Runtime.UUIDDisplay
	source := "the runtime setting"
	if opts.UUIDDisplay != nil {
		value = *opts.UUIDDisplay
		source = "--uuid-display"
	} else if value == "" {
		value = string(uuiddisplay.Short)
	}
	mode := uuiddisplay.Mode(value)
	if mode != uuiddisplay.Short && mode != uuiddisplay.Full {
		return fmt.Errorf("invalid UUID display %q from %s; valid values are short and full\nACTION: Use --uuid-display=short or --uuid-display=full, or correct %s.", value, source, EnvUUIDDisplay)
	}
	opts.DisplayMode = mode
	return nil
}

// Out returns the stream for command output. It is never nil, so commands
// constructed outside Resolve still write somewhere harmless.
func (opts *AppOptions) Out() io.Writer {
	if opts == nil || opts.Stdout == nil {
		return io.Discard
	}
	return opts.Stdout
}

// Err returns the stream for diagnostics. It is never nil, for the same
// reason as Out.
func (opts *AppOptions) Err() io.Writer {
	if opts == nil || opts.Stderr == nil {
		return io.Discard
	}
	return opts.Stderr
}

// Context returns the invocation context. It is never nil, so a command built
// outside Run still has a context to pass to the store.
func (opts *AppOptions) Context() context.Context {
	if opts == nil || opts.Ctx == nil {
		return context.Background()
	}
	return opts.Ctx
}
