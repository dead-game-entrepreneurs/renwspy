package nas_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/dead-game-entrepreneurs/renwspy/pkg/protocol/nas"
)

func TestValueAlphabet(t *testing.T) {
	// 0xfb 0xff 0xbf is "+/+/" in standard base64; DWC writes ".-.-".
	require.Equal(t, ".-.-", nas.EncodeValue([]byte{0xfb, 0xff, 0xbf}))
	require.Equal(t, "MDAx", nas.EncodeValue([]byte("001")))
	require.Equal(t, "Wg**", nas.EncodeValue([]byte("Z")))
	for _, in := range []string{".-.-", "+/+/", ">?>?", " / /"} {
		b, err := nas.DecodeValue(in)
		require.NoError(t, err, in)
		require.Equal(t, []byte{0xfb, 0xff, 0xbf}, b, in)
	}
	for _, in := range []string{"Wg**", "Wg==", "Wg"} {
		b, err := nas.DecodeValue(in)
		require.NoError(t, err, in)
		require.Equal(t, "Z", string(b), in)
	}
	_, err := nas.DecodeValue("!!")
	require.Error(t, err)
}

func TestReply(t *testing.T) {
	body := nas.EncodeReply(map[string]string{"returncd": "001", "retry": "0", "locator": "gamespy.com"})
	require.Equal(t, "locator=Z2FtZXNweS5jb20*&retry=MA**&returncd=MDAx\x00", string(body))
	got, err := nas.DecodeReply(body)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"returncd": "001", "retry": "0", "locator": "gamespy.com"}, got)
	require.Equal(t, []byte{0}, nas.EncodeReply(nil))
}

func TestUTF16(t *testing.T) {
	le := []byte{'M', 0, 0xe9, 0, 'o', 0, 0, 0}
	require.Equal(t, "Méo", nas.UTF16(le, false))
	require.Equal(t, "Méo", nas.UTF16(nas.EncodeUTF16("Méo", true), true))
	require.Equal(t, le[:6], nas.EncodeUTF16("Méo", false))
	require.Equal(t, "M", nas.UTF16([]byte{'M', 0, 'x'}, false), "an odd byte is dropped")
}

func TestBase32(t *testing.T) {
	require.Equal(t, "0", nas.Base32(0))
	require.Equal(t, "v", nas.Base32(31))
	require.Equal(t, "10", nas.Base32(32))
	require.Equal(t, "7vvvvvvvv", nas.Base32(nas.MaxUserID))
}

func TestDateTime(t *testing.T) {
	at := time.Date(2026, 12, 16, 9, 8, 7, 0, time.FixedZone("x", 3600))
	require.Equal(t, "20261216080807", nas.DateTime(at))
}
