package mcp

import (
	"errors"
	"strings"
	"testing"
)

func TestLabelChatArgs(t *testing.T) {
	args, err := labelChatArgs(arguments{ChatJID: " 5511912345678@s.whatsapp.net ", Label: "Donos", Action: "add"})
	if err != nil || strings.Join(args, " ") != "chats label --chat 5511912345678@s.whatsapp.net --label Donos" {
		t.Fatalf("add = %v %v", args, err)
	}
	args, err = labelChatArgs(arguments{ChatJID: "x@s.whatsapp.net", Label: "3", Action: "remove"})
	if err != nil || args[1] != "unlabel" {
		t.Fatalf("remove = %v %v", args, err)
	}
	for _, a := range []arguments{{Label: "3", Action: "add"}, {ChatJID: "x", Action: "add"}, {ChatJID: "x", Label: "3", Action: "toggle"}} {
		if _, err := labelChatArgs(a); err == nil {
			t.Errorf("%+v should be refused", a)
		}
	}
}

func TestManageLabelArgs(t *testing.T) {
	two, big := 2, 20
	for _, tc := range []struct {
		a    arguments
		want string
	}{
		{arguments{Action: "edit", Label: "7", Name: "Donos ativos"}, "labels edit --id 7 --name Donos ativos"},
		{arguments{Action: "edit", Label: " 7 ", Name: " Donos ", Color: &two}, "labels edit --id 7 --name Donos --color 2"},
		{arguments{Action: "edit", Label: "7", Color: &two}, "labels edit --id 7 --color 2"},
		{arguments{Action: "delete", Label: "7"}, "labels delete --id 7"},
	} {
		args, err := manageLabelArgs(tc.a)
		if err != nil || strings.Join(args, " ") != tc.want {
			t.Errorf("%+v = %v %v, want %q", tc.a, args, err, tc.want)
		}
	}
	for _, a := range []arguments{{Action: "edit", Label: "7"}, {Action: "edit", Name: "x"},
		{Action: "delete"}, {Action: "edit", Label: "7", Color: &big}, {Action: "rename", Label: "7", Name: "x"}} {
		if _, err := manageLabelArgs(a); err == nil {
			t.Errorf("%+v should be refused", a)
		}
	}
	// A new label needs an account-wide id; the phone hands it out.
	if _, err := manageLabelArgs(arguments{Action: "create", Name: "Donos"}); err == nil || !strings.Contains(err.Error(), "created on the phone") {
		t.Errorf("create = %v", err)
	}
}

func TestFindLabel(t *testing.T) {
	labels := []waLabel{{ID: "1", Name: "Novo cliente"}, {ID: "2", Name: "Pago"}, {ID: "3", Name: "pago"}, {ID: "10", Name: "1"}, {ID: "11", Name: "\u200eUnread"}}
	if l, err := findLabel(labels, "unread"); err != nil || l.ID != "11" {
		t.Errorf("a name behind a direction mark = %+v %v", l, err)
	}
	if l, err := findLabel(labels, " novo CLIENTE"); err != nil || l.ID != "1" {
		t.Errorf("by name = %+v %v", l, err)
	}
	if l, err := findLabel(labels, "1"); err != nil || l.ID != "1" {
		t.Errorf("an id wins over a name: %+v %v", l, err)
	}
	if _, err := findLabel(labels, "Pago"); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Errorf("two labels with one name: %v", err)
	}
	if _, err := findLabel(labels, "Donos"); err == nil {
		t.Error("an unknown label should be refused")
	}
}

func TestChatsOfKeepsWholeChats(t *testing.T) {
	got := chatsOf([]labelAssociation{{ChatJID: "a"}, {ChatJID: "b", MessageID: "m"}})
	if len(got) != 1 || got[0] != "a" {
		t.Errorf("chats = %v", got)
	}
}

func TestLabelsUnsupported(t *testing.T) {
	err := labelsUnsupported(errors.New(`unknown command "labels" for "wacli"`))
	if err == nil || !strings.Contains(err.Error(), "later version of the app") {
		t.Errorf("err = %v", err)
	}
	stale := labelsUnsupported(errors.New("label 5 (Donos) was stored by an older wacli without its full definition; run `wacli sync --once`"))
	if stale == nil || strings.Contains(stale.Error(), "wacli") || !strings.Contains(stale.Error(), "restarting the app") {
		t.Errorf("stale label error = %v", stale)
	}
	if other := errors.New("boom"); labelsUnsupported(other) != other {
		t.Error("other errors pass through")
	}
}

// Labels show only on this account's devices, so they are filed with organise.
func TestLabelToolCategories(t *testing.T) {
	if ToolCategory("list_labels") != CategoryRead || ToolCategory("label_chat") != CategoryOrganise || ToolCategory("manage_label") != CategoryOrganise {
		t.Error("label tools are in the wrong category")
	}
}
