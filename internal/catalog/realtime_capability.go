package catalog

func (capabilities Capabilities) ServesRealtime() bool {
	return capabilities.Voice != nil && capabilities.Voice.Realtime
}

func withRealtimeSessions(voice *VoiceCapabilities) *VoiceCapabilities {
	if voice == nil {
		return &VoiceCapabilities{Realtime: true}
	}
	voice.Realtime = true
	return voice
}
