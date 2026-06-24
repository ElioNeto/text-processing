package downloader

import (
	"fmt"
	"os/exec"
	"strings"
)

func IsURL(input string) bool {
	return strings.HasPrefix(input, "https://") || strings.HasPrefix(input, "http://")
}

func Download(url, outputPath string) error {
	cmd := exec.Command("yt-dlp", "-o", outputPath, "-f", "best[ext=mp4]", url)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("erro ao baixar video: %w\n%s", err, output)
	}
	return nil
}
