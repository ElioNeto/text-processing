package downloader

import (
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

type VideoInfo struct {
	ID    string
	Title string
	URL   string
}

func IsURL(input string) bool {
	return strings.HasPrefix(input, "https://") || strings.HasPrefix(input, "http://")
}

func IsChannelURL(input string) bool {
	u, err := url.Parse(input)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Host)
	if !strings.Contains(host, "youtube.com") && !strings.Contains(host, "youtu.be") {
		return false
	}
	path := u.Path
	return strings.HasPrefix(path, "/@") ||
		strings.HasPrefix(path, "/channel/") ||
		strings.HasPrefix(path, "/c/")
}

func IsPlaylistURL(input string) bool {
	u, err := url.Parse(input)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Host)
	if !strings.Contains(host, "youtube.com") && !strings.Contains(host, "youtu.be") {
		return false
	}
	// Só considera playlist se for URL de playlist (não video com list param)
	return strings.HasPrefix(u.Path, "/playlist") && u.Query().Has("list")
}

func Download(url, outputPath string) error {
	cmd := exec.Command("yt-dlp", "-o", outputPath, "-f", "best[ext=mp4]", url)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("erro ao baixar video: %w\n%s", err, output)
	}
	return nil
}

func ListChannelVideos(channelURL string) ([]VideoInfo, error) {
	cmd := exec.Command("yt-dlp",
		"--flat-playlist",
		"--ignore-errors",
		"--print", "%(id)s\t%(title)s",
		channelURL,
	)
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("erro ao listar vídeos do canal: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	var videos []VideoInfo
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 0 || parts[0] == "" {
			continue
		}
		video := VideoInfo{
			ID:  parts[0],
			URL: fmt.Sprintf("https://youtube.com/watch?v=%s", parts[0]),
		}
		if len(parts) >= 2 {
			video.Title = parts[1]
		}
		videos = append(videos, video)
	}
	return videos, nil
}

func GetChannelName(channelURL string) (string, error) {
	cmd := exec.Command("yt-dlp", "--print", "channel", channelURL)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("erro ao obter nome do canal: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func GetPlaylistName(playlistURL string) (string, error) {
	cmd := exec.Command("yt-dlp", "--print", "playlist", playlistURL)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("erro ao obter nome da playlist: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
