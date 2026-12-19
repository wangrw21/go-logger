package logger

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type messageTestStruct struct {
	Name string
}

func TestAppendArgs(t *testing.T) {
	sentinelErr := errors.New("boom")
	tests := []struct {
		name string
		args []any
		want string
	}{
		{name: "no arguments", want: ""},
		{name: "single string", args: []any{"message"}, want: "message"},
		{name: "strings and numbers", args: []any{"定时任务回调", "uid", int64(10001), "method", "GET", "err", sentinelErr}, want: "定时任务回调 uid 10001 method GET err boom"},
		{name: "mixed values", args: []any{"int", 1, "uint64", uint64(2), "bool", true, "float", 1.5}, want: "int 1 uint64 2 bool true float 1.5"},
		{name: "nil and struct", args: []any{nil, messageTestStruct{Name: "test"}}, want: "<nil> {test}"},
		{name: "custom stringer", args: []any{testStringer("value"), "tail"}, want: "value tail"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(appendArgs(nil, tt.args...)); got != tt.want {
				t.Fatalf("appendArgs() = %q, want %q", got, tt.want)
			}
			if len(tt.args) == 1 {
				if got, want := string(appendArgs(nil, tt.args...)), fmt.Sprint(tt.args[0]); got != want {
					t.Fatalf("single argument formatting = %q, want fmt.Sprint result %q", got, want)
				}
			}
		})
	}

	values := []any{
		"string", int(1), int64(-2), uint64(3), true, false, float32(1.25), float64(-2.5),
		sentinelErr, nil, messageTestStruct{Name: "test"}, &messageTestStruct{Name: "pointer"},
		testStringer("stringer"),
	}
	var nilErr *testNilError
	values = append(values, error(nilErr))
	for _, value := range values {
		t.Run(fmt.Sprintf("single/%T", value), func(t *testing.T) {
			if got, want := string(appendArgs(nil, value)), fmt.Sprint(value); got != want {
				t.Fatalf("single argument formatting = %q, want fmt.Sprint result %q", got, want)
			}
		})
	}
}

type countingError struct {
	calls *int
}

func (e countingError) Error() string {
	*e.calls++
	return "counted"
}

func TestAppendArgsErrorCalledOnce(t *testing.T) {
	calls := 0
	got := string(appendArgs(nil, countingError{calls: &calls}))
	if got != "counted" {
		t.Fatalf("appendArgs() = %q, want %q", got, "counted")
	}
	if calls != 1 {
		t.Fatalf("Error() called %d times, want 1", calls)
	}
}

func TestAppendArgsLongMessageSingleAllocation(t *testing.T) {
	args := longAppendArgs()
	if got, want := string(appendArgs(nil, args...)), fmt.Sprint(args...); got != want {
		t.Fatalf("appendArgs() = %q, want %q", got, want)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		_ = appendArgs(nil, args...)
	}); allocs > 1 {
		t.Fatalf("appendArgs() allocated %.2f times per call, want at most 1", allocs)
	}
}

type testStringer string

func (s testStringer) String() string { return string(s) }

type testNilError struct{}

func (*testNilError) Error() string { return "unexpected Error call on nil receiver" }

func TestNonFormattedMessageOutputPaths(t *testing.T) {
	const message = "定时任务回调 uid 10001 method GET err boom"
	args := []any{"定时任务回调", "uid", int64(10001), "method", "GET", "err", errors.New("boom")}

	tests := []struct {
		name      string
		file      bool
		console   bool
		format    _FORMAT
		formatter string
	}{
		{name: "file only", file: true, format: FORMAT_LEVELFLAG, formatter: "{message}\n"},
		{name: "console only", console: true, format: FORMAT_LEVELFLAG, formatter: "{message}\n"},
		{name: "file and console", file: true, console: true, format: FORMAT_LEVELFLAG, formatter: "{message}\n"},
		{name: "FORMAT_NANO console", console: true, format: FORMAT_NANO},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := NewLogger()
			log.SetConsole(tt.console).SetFormat(tt.format).SetFormatter(tt.formatter)
			if tt.file {
				filename := filepath.Join(t.TempDir(), "message.log")
				if _, err := log.SetRollingFileLoop(filepath.Dir(filename), filepath.Base(filename), 1, GB, 0); err != nil {
					t.Fatal(err)
				}
				log.SetConsole(tt.console)
			}

			var consoleOutput []byte
			writeLog := func() { log.Info(args...) }
			if tt.console {
				consoleOutput = captureStdout(t, writeLog)
			} else {
				writeLog()
			}

			if tt.file {
				if err := log._filehandler.close(); err != nil {
					t.Fatal(err)
				}
				content, err := os.ReadFile(filepath.Join(log._fileDir, log._fileName))
				if err != nil {
					t.Fatal(err)
				}
				if got, want := string(content), message+"\n"; got != want {
					t.Fatalf("file output = %q, want %q", got, want)
				}
				if tt.console && !reflect.DeepEqual(consoleOutput, content) {
					t.Fatalf("console output %q differs from file output %q", consoleOutput, content)
				}
			} else if tt.console {
				if got, want := string(consoleOutput), message+"\n"; got != want {
					t.Fatalf("console output = %q, want %q", got, want)
				}
			}
		})
	}
}

func TestNonFormattedMessageWithFormatterAndAttrFormat(t *testing.T) {
	t.Run("custom formatter", func(t *testing.T) {
		log := NewLogger()
		log.SetConsole(false).SetFormat(FORMAT_LEVELFLAG).SetFormatter("message={message}\n")
		filename := filepath.Join(t.TempDir(), "formatted.log")
		if _, err := log.SetRollingFileLoop(filepath.Dir(filename), filepath.Base(filename), 1, GB, 0); err != nil {
			t.Fatal(err)
		}
		log.Info("key", 42, "error", errors.New("boom"))
		if err := log._filehandler.close(); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(content), "message=key 42 error boom\n"; got != want {
			t.Fatalf("file output = %q, want %q", got, want)
		}
	})

	t.Run("attribute formatter", func(t *testing.T) {
		log := NewLogger()
		log.SetConsole(false).SetFormat(FORMAT_LEVELFLAG).SetFormatter("message={message}\n")
		log.SetOption(&Option{
			Level:     LEVEL_ALL,
			Console:   false,
			Format:    FORMAT_LEVELFLAG,
			Formatter: "message={message}\n",
			AttrFormat: &AttrFormat{
				SetBodyFmt: func(_ LEVELTYPE, msg []byte) []byte {
					return append([]byte("attr:"), msg...)
				},
			},
		})
		filename := filepath.Join(t.TempDir(), "attr.log")
		if _, err := log.SetRollingFileLoop(filepath.Dir(filename), filepath.Base(filename), 1, GB, 0); err != nil {
			t.Fatal(err)
		}
		log.Info("key", "value")
		if err := log._filehandler.close(); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filename)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := string(content), "attr:message=key value\n"; got != want {
			t.Fatalf("file output = %q, want %q", got, want)
		}
	})
}

func TestNonFormattedLevelsAndFprintlnSeparateArguments(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "levels.log")
	log := NewLogger()
	log.SetConsole(false).SetFormat(FORMAT_NANO)
	if _, err := log.SetRollingFileLoop(filepath.Dir(filename), filepath.Base(filename), 1, GB, 0); err != nil {
		t.Fatal(err)
	}
	log.Debug("debug", "message")
	log.Info("info", "message")
	log.Warn("warn", "message")
	log.Error("error", "message")
	log.Fatal("fatal", "message")
	if err := log._filehandler.close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "debug message\ninfo message\nwarn message\nerror message\nfatal message\n"; got != want {
		t.Fatalf("file output = %q, want %q", got, want)
	}

	consoleOutput := captureStdout(t, func() {
		fprintln(nil, FORMAT_NANO, LEVEL_INFO, LEVEL_ALL, 1, nil, nil, "fallback", "message")
	})
	if got, want := string(consoleOutput), "fallback message\n"; got != want {
		t.Fatalf("fprintln output = %q, want %q", got, want)
	}
}

func TestFormattedLoggingAndRawWritesUnchanged(t *testing.T) {
	log := NewLogger()
	log.SetConsole(false).SetFormat(FORMAT_NANO)
	filename := filepath.Join(t.TempDir(), "formatted.log")
	if _, err := log.SetRollingFileLoop(filepath.Dir(filename), filepath.Base(filename), 1, GB, 0); err != nil {
		t.Fatal(err)
	}
	log.Infof("%s:%d", "key", 42)
	if n, err := log.Write([]byte("raw")); err != nil || n != len("raw") {
		t.Fatalf("Write() = (%d, %v), want (%d, nil)", n, err, len("raw"))
	}
	if _, err := log.WriteBin([]byte{0, 1}); err != nil {
		t.Fatalf("WriteBin() error = %v, want nil", err)
	}
	if err := log._filehandler.close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(content), "key:42\nraw\x00\x01"; got != want {
		t.Fatalf("file output = %q, want %q", got, want)
	}
}

func captureStdout(t *testing.T, fn func()) []byte {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = previous }()

	fn()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	return output
}

func BenchmarkAppendArgs(b *testing.B) {
	args := longAppendArgs()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = appendArgs(nil, args...)
	}
}

func BenchmarkFmtAppendLegacy(b *testing.B) {
	args := longAppendArgs()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = fmt.Append([]byte{}, args...)
	}
}

func longAppendArgs() []any {
	return []any{
		"定时任务回调", "uid", int64(10001), "method", "GET",
		"url", "http://api.ymiot.net/api/park/getservertime",
		"result", `{"resultcode":1,"dateTime":"2026-12-19 10:29:12"}`,
		"err", errors.New("dial tcp 192.168.2.160:8000: connectex: No connection could be made"),
	}
}
