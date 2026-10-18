package views

import (
	"net/url"
	"testing"
)

func TestMapLink(t *testing.T) {
	if mapLink("未確認住所", false) != nil || mapLink("", true) != nil {
		t.Fatal("unconfirmed or blank map")
	}
	address := "東京都中央区架空の建物"
	link := mapLink(address, true)
	if link == nil {
		t.Fatal("missing map")
	}
	u, err := url.Parse(*link)
	if err != nil || u.Query().Get("query") != address {
		t.Fatal("address escaped incorrectly")
	}
}
