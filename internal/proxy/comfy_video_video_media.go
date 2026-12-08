package proxy

import (
	"fmt"

	"tensors-router/internal/comfyvideo"
)

func (loader *comfyVideoMediaLoader) videos(params comfyvideo.Params, media *comfyVideoMedia) error {
	if params.ControlVideo != "" {
		video, err := loader.video(params.ControlVideo)
		if err != nil {
			return err
		}
		media.controlVideo = video
	}
	for _, name := range params.ReferenceVideos {
		video, err := loader.video(name)
		if err != nil {
			return err
		}
		media.referenceVideos = append(media.referenceVideos, video)
	}
	return nil
}

func (loader *comfyVideoMediaLoader) video(name string) (comfyUploadedMedia, error) {
	media, err := loader.load(name, "video")
	if err != nil {
		return comfyUploadedMedia{}, err
	}
	if !media.isVideo() {
		return comfyUploadedMedia{}, &comfyVideoRequestError{message: fmt.Sprintf("workflow loads %q as a video, but it was not uploaded as a video", name)}
	}
	return media, nil
}

func setVideoDataURLFields(body map[string]any, media comfyVideoMedia) {
	if len(media.controlVideo.content) > 0 {
		body["control_video"] = mediaDataURL(media.controlVideo)
	}
	if len(media.referenceVideos) > 0 {
		body["ref_videos"] = mediaDataURLs(media.referenceVideos)
	}
}
