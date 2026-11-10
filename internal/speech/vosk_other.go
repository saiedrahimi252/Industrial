//go:build !windows

package speech

import "errors"

func RecognizePCM([]byte) (string, error) {
	return "", errors.New("Vosk speech recognition is available in the Windows server build")
}
