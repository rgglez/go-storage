package oss_test

import (
	"testing"

	oss "github.com/rgglez/go-storage/services/oss/v3"
	"github.com/rgglez/go-storage/v5/services"
)

func TestFactoryString(t *testing.T) {
	got, err := services.NewFactoryFromString("oss://my-bucket/data/?credential=hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET&endpoint=https://oss-cn-hangzhou.aliyuncs.com&location=cn-hangzhou")
	if err != nil {
		t.Fatal(err)
	}
	want := oss.Factory{Name: "my-bucket", WorkDir: "/data/", Credential: "hmac:ACCESS_KEY_ID:ACCESS_KEY_SECRET", Endpoint: "https://oss-cn-hangzhou.aliyuncs.com", Location: "cn-hangzhou"}
	if *got.(*oss.Factory) != want {
		t.Fatal("documented OSS connection parsed incorrectly")
	}
}
