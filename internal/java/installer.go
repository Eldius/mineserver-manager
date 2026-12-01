package java

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/eldius/mineserver-manager/internal/archive"
	"github.com/eldius/mineserver-manager/internal/httpx"
	"github.com/eldius/mineserver-manager/internal/logger"
)

const (
	jdkDownloadURLPattern = "https://api.adoptium.net/v3/binary/latest/{feature_version}/{release_type}/{os}/{arch}/{image_type}/{jvm_impl}/{heap_size}/{vendor}"
)

// Download downloads JVM package
func Download(ctx context.Context, v int, arch, osName string, timeout time.Duration) (string, error) {

	u := getDownloadURL(v, arch, osName)

	tempDir, err := os.MkdirTemp(os.TempDir(), "mine-installer-*")
	if err != nil {
		err = fmt.Errorf("creating temp folder to save java runtime (osName: %s/arch: %s/v: %d): %w", osName, arch, v, err)
		return "", err
	}

	dest := filepath.Join(tempDir, "jre-"+osName+"-"+arch+"-"+strconv.Itoa(v))
	if err := httpx.DownloadFile(ctx, timeout, u, dest); err != nil {
		err = fmt.Errorf("downloading java runtime: %w", err)
		return "", err
	}

	return dest, nil
}

// Install downloads and unpack JDK to a destination folder
func Install(ctx context.Context, dest string, v int, arch, osName string, timeout time.Duration) (string, error) {
	log := logger.GetLogger().With(slog.String("action", "install_jdk"), slog.Int("jdk_version", v))

	jdkPackage, err := Download(ctx, v, arch, osName, timeout)
	if err != nil {
		err = fmt.Errorf("downloading java runtime to install: %w", err)
		return "", err
	}
	defer func() {
		_ = os.RemoveAll(filepath.Dir(jdkPackage))
	}()

	if err = archive.UnpackTarGZ(ctx, jdkPackage, dest); err != nil {
		err = fmt.Errorf("unpacking jdk package: %w", err)
		log.With("error", err).ErrorContext(ctx, "Failed to unpack JDK package")
		return "", err
	}

	jdkUnpacked, err := findJDKUnpackedFolder(dest)
	if err != nil {
		err = fmt.Errorf("finding unpacked jdk root folder: %w", err)
		log.With("error", err).ErrorContext(ctx, "Failed to unpack JDK package")
		return "", err
	}

	jdkBasePath := filepath.Join(dest, "jdk")
	log.With(
		slog.String("dest", dest),
		slog.String("jdk_unpacked", jdkUnpacked),
		slog.String("jdk_package", jdkPackage),
		slog.String("jdk_new_folder", jdkBasePath),
	).Info("Found JDK folder")

	if err := os.Rename(jdkUnpacked, jdkBasePath); err != nil {
		err = fmt.Errorf("renaming unpacked jdk root folder: %w", err)
		log.With("error", err).ErrorContext(ctx, "Failed to unpack JDK package")
		return "", err
	}
	return jdkBasePath, nil
}

func findJDKUnpackedFolder(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		err = fmt.Errorf("reading jdk root folder (%s): %w", root, err)
		return "", err
	}

	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "jdk") {
			return filepath.Join(root, entry.Name()), nil
		}
	}

	return "", fmt.Errorf("%w: no jdk-* folder found in %s", ErrJavaInstallFailed, root)
}

func getDownloadURL(v int, arch, osName string) string {
	u := strings.Replace(jdkDownloadURLPattern, "{feature_version}", strconv.Itoa(v), -1)
	u = strings.Replace(u, "{release_type}", "ga", -1)
	u = strings.Replace(u, "{os}", osName, -1)
	u = strings.Replace(u, "{arch}", translateArchName(arch), -1)
	u = strings.Replace(u, "{image_type}", "jre", -1)
	u = strings.Replace(u, "{jvm_impl}", "hotspot", -1)
	u = strings.Replace(u, "{heap_size}", "normal", -1)
	return strings.Replace(u, "{vendor}", "eclipse", -1)
}

func translateArchName(arch string) string {
	switch arch {
	case "amd64":
		return "x64"
	case "386":
		return "x86"
	case "arm64":
		return "aarch64"
	default:
		return arch
	}
}
