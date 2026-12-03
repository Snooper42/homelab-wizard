package docker

import (
	"context"
	"io"
	"testing"
)

type linesRunner struct{ out string }

func (r linesRunner) Output(context.Context, string, ...string) ([]byte, error) {
	return []byte(r.out), nil
}
func (r linesRunner) Stream(context.Context, string, string, ...string) error  { return nil }
func (r linesRunner) Pipe(context.Context, io.Writer, string, ...string) error { return nil }

// Docker 29's docker image ls --no-trunc --format '{{json .}}', as read on Dec 2.
func TestImages(t *testing.T) {
	out := `{"Containers":"1","CreatedAt":"2026-12-02 22:46:43 +0000 UTC","CreatedSince":"31 minutes ago","Digest":"<none>","ID":"sha256:3f8b3852b29be71c5cc3d070350d9993931323c96d0fadfbc64235794b3fc1af","Repository":"linuxserver/lidarr","SharedSize":"N/A","Size":"435MB","Tag":"latest","UniqueSize":"N/A"}
not json

{"Containers":"N/A","ID":"sha256:aaa","Repository":"<none>","Size":"1GB","Tag":"<none>"}
`
	c := &Client{Runner: linesRunner{out}, Bin: "docker"}
	list, err := c.Images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Ref() != "linuxserver/lidarr:latest" || list[0].ID != "sha256:3f8b3852b29be71c5cc3d070350d9993931323c96d0fadfbc64235794b3fc1af" || list[0].Size != "435MB" || list[1].Repository != "<none>" {
		t.Fatalf("%+v", list)
	}
}
