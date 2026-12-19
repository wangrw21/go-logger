package logger

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentWritesArePersisted(t *testing.T) {
	log := NewLogger()
	log.SetConsole(false).SetFormat(FORMAT_NANO)
	if _, err := log.SetRollingFileLoop(t.TempDir(), "concurrent.log", 1, GB, 0); err != nil {
		t.Fatal(err)
	}

	log.Info("warmup")
	const workers, entriesPerWorker = 8, 50
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for entry := 0; entry < entriesPerWorker; entry++ {
				log.Info(fmt.Sprintf("worker-%d-entry-%d", worker, entry))
			}
		}(worker)
	}
	wg.Wait()
	if err := log._filehandler.close(); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(filepath.Join(log._fileDir, log._fileName))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	want := 1 + workers*entriesPerWorker
	if len(lines) != want {
		t.Fatalf("got %d persisted log lines, want %d", len(lines), want)
	}
	persisted := make(map[string]int, len(lines))
	for _, line := range lines {
		persisted[line]++
	}
	if persisted["warmup"] != 1 {
		t.Errorf("warmup log persisted %d times, want 1", persisted["warmup"])
	}
	for worker := 0; worker < workers; worker++ {
		for entry := 0; entry < entriesPerWorker; entry++ {
			line := fmt.Sprintf("worker-%d-entry-%d", worker, entry)
			if persisted[line] != 1 {
				t.Errorf("log %q persisted %d times, want 1", line, persisted[line])
			}
		}
	}
}

func TestConcurrentSetOptionAndLogging(t *testing.T) {
	log := NewLogger()
	log.SetConsole(false)
	filename := filepath.Join(t.TempDir(), "config.log")
	option := &Option{
		Console: false,
		Format:  FORMAT_NANO,
		Level:   LEVEL_ALL,
		FileOption: &FileSizeMode{
			Filename: filename,
			Maxsize:  1 << 30,
		},
	}
	log.SetOption(option)
	const iterations = 100

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < iterations; i++ {
			log.Info("concurrent log")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < iterations; i++ {
			log.SetOption(option)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < iterations; i++ {
			log.SetLevel(LEVEL_ALL)
			log.SetFormat(FORMAT_NANO)
			log.SetFormatter("")
			log.SetConsole(false)
			log.SetLevelOption(LEVEL_INFO, &LevelOption{Format: FORMAT_NANO})
		}
	}()
	wg.Wait()
	if log._filehandler != nil {
		if err := log._filehandler.close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConcurrentTimerManagement(t *testing.T) {
	log := NewLogger()
	defer log.zeroTimerStop()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			log.zeroTimer()
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			log.zeroTimerStop()
		}
	}()
	wg.Wait()
}

func TestConcurrentRelativeFilenameFormatting(t *testing.T) {
	log := NewLogger()
	log.SetOption(&Option{
		Console: false,
		Format:  FORMAT_RELATIVEFILENAME,
		Level:   LEVEL_ALL,
		FileOption: &FileSizeMode{
			Filename: filepath.Join(t.TempDir(), "relative.log"),
			Maxsize:  1 << 30,
		},
	})

	const workers, entriesPerWorker = 8, 50
	var wg sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for entry := 0; entry < entriesPerWorker; entry++ {
				log.Info("relative path log")
			}
		}()
	}
	wg.Wait()
	if err := log._filehandler.close(); err != nil {
		t.Fatal(err)
	}
}
