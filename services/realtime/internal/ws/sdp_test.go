package ws

import "testing"

func TestBasicSDPCheck(t *testing.T) {
	good := "v=0\r\no=- 1 2 IN IP4 0.0.0.0\r\ns=-\r\nt=0 0\r\n"
	if err := BasicSDPCheck(good); err != nil {
		t.Fatal(err)
	}
	if err := BasicSDPCheck("v=0\no=1"); err == nil {
		t.Fatal("want error for truncated sdp")
	}
}
