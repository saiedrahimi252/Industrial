//go:build windows

package speech

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
)

type voskAPI struct {
	modelNew    func(*byte) uintptr
	modelFree   func(uintptr)
	recNew      func(uintptr, float32) uintptr
	recAccept   func(uintptr, *byte, int32) int32
	recResult   func(uintptr) uintptr
	recFinal    func(uintptr) uintptr
	recFree     func(uintptr)
	setLogLevel func(int32)
}

var (
	once    sync.Once
	api     *voskAPI
	model   uintptr
	initErr error
)

func cstr(s string) *byte {
	b := append([]byte(s), 0)
	return &b[0]
}

func ctext(p uintptr) string {
	if p == 0 {
		return ""
	}
	b := make([]byte, 0, 128)
	for i := uintptr(0); i < 1<<20; i++ {
		v := *(*byte)(unsafe.Pointer(p + i))
		if v == 0 {
			break
		}
		b = append(b, v)
	}
	return string(b)
}

func initialize() {
	mp := strings.TrimSpace(os.Getenv("VOSK_MODEL_PATH"))
	if mp == "" {
		mp = "C:\\voise\\vosk-model-small-fa-0.42"
	}
	dp := strings.TrimSpace(os.Getenv("VOSK_DLL_PATH"))
	if dp == "" {
		dp = "C:\\voise\\libvosk.dll"
	}
	if st, e := os.Stat(mp); e != nil || !st.IsDir() {
		initErr = fmt.Errorf("پوشه مدل پیدا نشد: %s", mp)
		return
	}
	if _, e := os.Stat(dp); e != nil {
		initErr = fmt.Errorf("فایل libvosk.dll پیدا نشد: %s", dp)
		return
	}
	_ = os.Setenv("PATH", filepath.Dir(dp)+";"+os.Getenv("PATH"))
	h, e := syscall.LoadLibrary(dp)
	if e != nil {
		initErr = fmt.Errorf("بارگذاری libvosk.dll ناموفق بود: %w", e)
		return
	}
	a := &voskAPI{}
	purego.RegisterLibFunc(&a.modelNew, uintptr(h), "vosk_model_new")
	purego.RegisterLibFunc(&a.modelFree, uintptr(h), "vosk_model_free")
	purego.RegisterLibFunc(&a.recNew, uintptr(h), "vosk_recognizer_new")
	purego.RegisterLibFunc(&a.recAccept, uintptr(h), "vosk_recognizer_accept_waveform")
	purego.RegisterLibFunc(&a.recResult, uintptr(h), "vosk_recognizer_result")
	purego.RegisterLibFunc(&a.recFinal, uintptr(h), "vosk_recognizer_final_result")
	purego.RegisterLibFunc(&a.recFree, uintptr(h), "vosk_recognizer_free")
	purego.RegisterLibFunc(&a.setLogLevel, uintptr(h), "vosk_set_log_level")
	a.setLogLevel(-1)
	model = a.modelNew(cstr(mp))
	if model == 0 {
		initErr = errors.New("بارگذاری مدل فارسی Vosk ناموفق بود")
		return
	}
	api = a
}

func RecognizePCM(pcm []byte) (string, error) {
	if len(pcm) < 3200 || len(pcm)%2 != 0 {
		return "", errors.New("داده صوتی PCM نامعتبر است")
	}
	once.Do(initialize)
	if initErr != nil {
		return "", initErr
	}
	rec := api.recNew(model, 16000)
	if rec == 0 {
		return "", errors.New("ساخت تشخیص‌دهنده Vosk ناموفق بود")
	}
	defer api.recFree(rec)
	var out strings.Builder
	add := func(p uintptr) {
		var x struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(ctext(p)), &x) == nil && strings.TrimSpace(x.Text) != "" {
			if out.Len() > 0 {
				out.WriteByte(' ')
			}
			out.WriteString(strings.TrimSpace(x.Text))
		}
	}
	for off := 0; off < len(pcm); off += 8000 {
		end := off + 8000
		if end > len(pcm) {
			end = len(pcm)
		}
		if api.recAccept(rec, &pcm[off], int32(end-off)) == 1 {
			add(api.recResult(rec))
		}
	}
	add(api.recFinal(rec))
	return strings.TrimSpace(out.String()), nil
}
