//go:build windows

package main

import (
	"codexpet/reconstruction/animation"
	"testing"
)

func TestUserAudioSinglePhrasesAndLaughStop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		seconds float64
	}{{"fan", 1.53}, {"roll", 1.65}, {"power", .95}} {
		b, e := userSoundFiles.ReadFile("audio/user/" + tc.name + ".pcm")
		if e != nil || len(b) == 0 || float64(len(b))/44100 > tc.seconds+.02 {
			t.Fatalf("%s contains unexpected repeated audio", tc.name)
		}
	}
	var host desktopHost
	host.userAudio.play("fan", .1)
	if len(host.userAudio.voices) == 0 {
		t.Skip("audio output device unavailable")
	}
	defer host.userAudio.stop("")
	host.syncLaughAudio(animation.ToLaugh)
	if len(host.userAudio.voices) != 2 {
		t.Fatal("laugh interrupted the skill channel")
	}
	host.syncLaughAudio(animation.Laugh)
	if len(host.userAudio.voices) != 2 {
		t.Fatal("laugh restarted during the animation")
	}
	host.syncLaughAudio(animation.Idle)
	if len(host.userAudio.voices) != 1 || host.userAudio.voices[0].kind != "fan" {
		t.Fatal("laugh did not stop independently at animation end")
	}
}
