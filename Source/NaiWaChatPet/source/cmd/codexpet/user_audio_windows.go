//go:build windows

package main

import (
	"embed"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"codexpet/reconstruction/animation"
	"codexpet/reconstruction/play"
)

//go:embed audio/user/*.pcm
var userSoundFiles embed.FS

var userAudioDLL = syscall.NewLazyDLL("winmm.dll")
var userWaveOpen = userAudioDLL.NewProc("waveOutOpen")
var userWavePrepare = userAudioDLL.NewProc("waveOutPrepareHeader")
var userWaveWrite = userAudioDLL.NewProc("waveOutWrite")
var userWaveUnprepare = userAudioDLL.NewProc("waveOutUnprepareHeader")
var userWaveReset = userAudioDLL.NewProc("waveOutReset")
var userWaveClose = userAudioDLL.NewProc("waveOutClose")
var userWaveVolume = userAudioDLL.NewProc("waveOutSetVolume")

type userWaveFormat struct {
	Tag, Channels      uint16
	Samples, Bytes     uint32
	Align, Bits, Extra uint16
}
type userWaveHeader struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type userVoice struct {
	kind   string
	handle uintptr
	data   []byte
	header userWaveHeader
	pin    runtime.Pinner
}
type userAudioPlayer struct {
	voices      []*userVoice
	laughActive bool
}

func (p *userAudioPlayer) play(kind string, volume float64) {
	if volume <= 0 {
		return
	}
	p.collect()
	if len(p.voices) >= 8 {
		p.stopVoice(0)
		if len(p.voices) >= 8 {
			return
		}
	}
	data, err := userSoundFiles.ReadFile("audio/user/" + kind + ".pcm")
	if err != nil || len(data) == 0 {
		return
	}
	v := &userVoice{kind: kind, data: data}
	format := userWaveFormat{Tag: 1, Channels: 1, Samples: 22050, Bytes: 44100, Align: 2, Bits: 16}
	status, _, _ := userWaveOpen.Call(uintptr(unsafe.Pointer(&v.handle)), 0xffffffff, uintptr(unsafe.Pointer(&format)), 0, 0, 0)
	if status != 0 {
		_, _ = logDiagnostic(fmt.Errorf("audio open: %d", status))
		return
	}
	v.pin.Pin(&v.data[0])
	v.pin.Pin(&v.header)
	v.header.Data = uintptr(unsafe.Pointer(&v.data[0]))
	v.header.Length = uint32(len(v.data))
	if status, _, _ = userWavePrepare.Call(v.handle, uintptr(unsafe.Pointer(&v.header)), unsafe.Sizeof(v.header)); status != 0 {
		userWaveClose.Call(v.handle)
		v.pin.Unpin()
		_, _ = logDiagnostic(fmt.Errorf("audio prepare: %d", status))
		return
	}
	level := uint32(max(0, min(1, volume)) * 65535)
	userWaveVolume.Call(v.handle, uintptr(level|level<<16))
	if status, _, _ = userWaveWrite.Call(v.handle, uintptr(unsafe.Pointer(&v.header)), unsafe.Sizeof(v.header)); status != 0 {
		userWaveUnprepare.Call(v.handle, uintptr(unsafe.Pointer(&v.header)), unsafe.Sizeof(v.header))
		userWaveClose.Call(v.handle)
		v.pin.Unpin()
		_, _ = logDiagnostic(fmt.Errorf("audio write: %d", status))
		return
	}
	p.voices = append(p.voices, v)
}
func (p *userAudioPlayer) collect() {
	for i := len(p.voices) - 1; i >= 0; i-- {
		v := p.voices[i]
		if status, _, _ := userWaveUnprepare.Call(v.handle, uintptr(unsafe.Pointer(&v.header)), unsafe.Sizeof(v.header)); status == 0 {
			userWaveClose.Call(v.handle)
			v.pin.Unpin()
			p.voices = append(p.voices[:i], p.voices[i+1:]...)
		}
	}
}
func (p *userAudioPlayer) stopVoice(i int) {
	v := p.voices[i]
	if status, _, _ := userWaveReset.Call(v.handle); status != 0 {
		_, _ = logDiagnostic(fmt.Errorf("audio reset: %d", status))
		return
	}
	if status, _, _ := userWaveUnprepare.Call(v.handle, uintptr(unsafe.Pointer(&v.header)), unsafe.Sizeof(v.header)); status != 0 {
		_, _ = logDiagnostic(fmt.Errorf("audio unprepare: %d", status))
		return
	}
	userWaveClose.Call(v.handle)
	v.pin.Unpin()
	p.voices = append(p.voices[:i], p.voices[i+1:]...)
}
func (p *userAudioPlayer) stop(kind string) {
	for i := len(p.voices) - 1; i >= 0; i-- {
		if kind == "" || p.voices[i].kind == kind {
			p.stopVoice(i)
		}
	}
}
func (a *desktopHost) userSkillSound(id play.SkillID) {
	if a.play == nil || a.play.settings.Game == nil {
		return
	}
	kind := map[play.SkillID]string{play.FanSkill: "fan", play.RollSkill: "roll", play.PowerSkill: "power"}[id]
	if kind != "" {
		a.userAudio.play(kind, a.play.settings.Game.Volume)
	}
}
func (a *desktopHost) syncLaughAudio(state animation.State) {
	p := &a.userAudio
	p.collect()
	active := !a.combatActive() && (state == animation.ToLaugh || state == animation.Laugh || state == animation.FromLaugh)
	if active && !p.laughActive {
		p.play("laugh", .8)
	}
	if !active && p.laughActive {
		p.stop("laugh")
	}
	p.laughActive = active
}
