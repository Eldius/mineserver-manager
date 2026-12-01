package java

import (
	"context"
	"testing"
	"time"

	"github.com/h2non/gock"
	"github.com/stretchr/testify/assert"
)

func TestDownloadErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("given an unsupported version should return ErrVersionNotSupported", func(t *testing.T) {
		_, err := Download(ctx, 99, "amd64", "linux", time.Second)
		assert.ErrorIs(t, err, ErrVersionNotSupported)
	})

	t.Run("given an unsupported platform should return ErrPlatformNotSupported", func(t *testing.T) {
		_, err := Download(ctx, 17, "amd64", "windows", time.Second)
		assert.ErrorIs(t, err, ErrPlatformNotSupported)
	})

	t.Run("given an unsupported arch should return ErrPlatformNotSupported", func(t *testing.T) {
		_, err := Download(ctx, 17, "ppc64", "linux", time.Second)
		assert.ErrorIs(t, err, ErrPlatformNotSupported)
	})
}

func TestTranslateArchName(t *testing.T) {
	tests := []struct{ input, want string }{
		{"amd64", "x64"}, {"386", "x86"}, {"arm64", "aarch64"},
		{"arm", "arm"}, {"ppc64", "ppc64"}, {"ppc64le", "ppc64le"},
		{"s390x", "s390x"}, {"riscv64", "riscv64"},
		{"x64", "x64"}, {"x86", "x86"}, {"x32", "x32"},
		{"aarch64", "aarch64"}, {"sparcv9", "sparcv9"}, {"unknown", "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := translateArchName(tt.input); got != tt.want {
				t.Errorf("translateArchName(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestInstallTranslatesArchitecture(t *testing.T) {
	defer gock.Off()
	gock.New("https://api.adoptium.net").
		Get("/v3/binary/latest/17/ga/linux/aarch64/jre/hotspot/normal/eclipse").
		Reply(500)
	_, _ = Install(context.Background(), t.TempDir(), 17, "arm64", "linux", time.Second)
	if !gock.IsDone() {
		t.Error("install did not request the translated architecture")
	}
}
