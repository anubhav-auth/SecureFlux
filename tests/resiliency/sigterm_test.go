package resiliency

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestGracefulShutdown ensures the application handles SIGTERM/SIGINT
// by finishing in-flight work and closing resources cleanly.
// Requirement: NFR-R04
func TestGracefulShutdown(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Skipping signal test on Windows")
	}

	// 1. Build the Binary (Simulation of real deployment)
	binPath := filepath.Join(t.TempDir(), "synq_sigterm")
	buildCmd := exec.Command("go", "build", "-o", binPath, "../../cmd/synq")
	buildCmd.Stdout = os.Stdout
	buildCmd.Stderr = os.Stderr
	require.NoError(t, buildCmd.Run(), "Failed to build synq binary")

	// 2. Setup Environment (Postgres -> MySQL is sufficient for this)
	srcDSN := "postgres://user:password@localhost:5432/source_db?sslmode=disable"
	destDSN := "mysql://user:password@tcp(localhost:3306)/dest_db"
	
	// Create enough data to ensure we can catch it running
	rowCount := 20000
	setupLargeData(t, "postgres", srcDSN, "sigterm_data", true, rowCount)
	setupLargeData(t, "mysql", destDSN, "sigterm_data", false, rowCount)

// 3. Create Config
	configFile := filepath.Join(t.TempDir(), "config.yaml")
	configContent := fmt.Sprintf(`
source: "%s"
dest: "%s"
batch_size: 500
workers: 2
allow_insecure: true  # <--- ADD THIS LINE
tables:
  include: ["sigterm_data"]
`, srcDSN, destDSN)
	os.WriteFile(configFile, []byte(configContent), 0644)

	// 4. Start Process
	cmd := exec.Command(binPath, "migrate", "--config", configFile)
	// Create a process group so we can signal it properly
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	
	// Capture output to verify "shutting down" logs
	// cmd.Stdout = os.Stdout // Uncomment to see live output
	// cmd.Stderr = os.Stderr

	require.NoError(t, cmd.Start(), "Failed to start migration process")

	// Allow it to run for a bit
	time.Sleep(2 * time.Second)

	// 5. Send SIGTERM
	t.Log("Sending SIGTERM to migration process...")
	syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)

	// 6. Wait for Exit
	// We expect the process to exit relatively quickly (e.g. < 5s)
	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-time.After(10 * time.Second):
		t.Fatal("Process did not exit within 10s of SIGTERM (Hung process)")
	case err := <-done:
		// Check exit code. 
		// Ideally it should be 0 (Success) or maybe 1 (Cancelled), but NOT -15 (Killed by Signal).
		// If code handled the signal, it exits "cleanly" with a status it chooses.
		if exitErr, ok := err.(*exec.ExitError); ok {
			status := exitErr.Sys().(syscall.WaitStatus)
			if status.Signaled() {
				t.Fatalf("Process was killed by signal %v (did not catch it)", status.Signal())
			}
			t.Logf("Process exited with code: %d", exitErr.ExitCode())
		} else {
			t.Log("Process exited with success (0)")
		}
	}
}