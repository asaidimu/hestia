package youtube

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// EnsureBinary downloads the platform-specific yt-dlp binary into dataDir/tools
// if it is not already present and executable. Returns the absolute path to the
// binary.
func EnsureBinary(dataDir string) (string, error) {
	toolsDir := filepath.Join(dataDir, "tools")
	if err := os.MkdirAll(toolsDir, 0700); err != nil {
		return "", fmt.Errorf("create tools dir: %w", err)
	}

	name := binaryName()
	dest := filepath.Join(toolsDir, name)

	if st, err := os.Stat(dest); err == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
		// Quick self-check
		if err := exec.Command(dest, "--version").Run(); err == nil {
			return dest, nil
		}
		// corrupt / wrong arch — re-download
		_ = os.Remove(dest)
	}

	url := downloadURL()
	if url == "" {
		return "", fmt.Errorf("unsupported platform %s/%s for yt-dlp", runtime.GOOS, runtime.GOARCH)
	}

	tmp := dest + ".tmp"
	if err := downloadFile(url, tmp); err != nil {
		return "", fmt.Errorf("download yt-dlp: %w", err)
	}
	if err := os.Chmod(tmp, 0755); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}

	// Verify
	if out, err := exec.Command(dest, "--version").CombinedOutput(); err != nil {
		return "", fmt.Errorf("yt-dlp binary verification failed: %w (%s)", err, string(out))
	}
	return dest, nil
}

func binaryName() string {
	switch runtime.GOOS {
	case "windows":
		return "yt-dlp.exe"
	default:
		return "yt-dlp"
	}
}

// Official yt-dlp release asset names (see https://github.com/yt-dlp/yt-dlp/releases).
func downloadURL() string {
	const base = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"
	switch runtime.GOOS {
	case "linux":
		switch runtime.GOARCH {
		case "amd64":
			return base + "yt-dlp_linux"
		case "arm64":
			return base + "yt-dlp_linux_aarch64"
		case "arm":
			return base + "yt-dlp_linux_armv7l"
		}
	case "darwin":
		// Universal binary works on both amd64 and arm64
		return base + "yt-dlp_macos"
	case "windows":
		switch runtime.GOARCH {
		case "amd64":
			return base + "yt-dlp.exe"
		case "arm64":
			return base + "yt-dlp_arm64.exe"
		}
	}
	return ""
}

func downloadFile(url, dest string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, resp.Body)
	return err
}
