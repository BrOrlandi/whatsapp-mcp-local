package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// WhatsApp Business labels (the app calls them Lists). wacli keeps the labels
// and their chats as it sees them sync, so the lists can miss what changed
// while this computer was off; a change made here reaches the phone too.

type waLabel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  int32  `json:"color"`
	Type   string `json:"type"`
	Active bool   `json:"active"`
}

type labelAssociation struct {
	ChatJID   string `json:"chat_jid"`
	MessageID string `json:"message_id"`
}

// labelsUnsupported explains the error of a wacli that has no labels yet.
func labelsUnsupported(err error) error {
	switch {
	case err == nil:
		return nil
	case strings.Contains(err.Error(), "unknown command"):
		return fmt.Errorf("the wacli inside this app does not handle WhatsApp labels yet; it comes with a later version of the app")
	case strings.Contains(err.Error(), "without its full definition"):
		// Labels seen before the update come back in full at the next sync start.
		return fmt.Errorf("this label has not synced in full since the app was updated; restarting the app syncs it again, then try once more")
	}
	return err
}

func (s *Server) readLabels(ctx context.Context) ([]waLabel, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	var out struct {
		Labels []waLabel `json:"labels"`
	}
	if err := s.cli.Decode(ctx, &out, "--read-only", "labels", "list"); err != nil {
		return nil, labelsUnsupported(err)
	}
	return out.Labels, nil
}

func (s *Server) labelChats(ctx context.Context, id string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	var out struct {
		Associations []labelAssociation `json:"associations"`
	}
	if err := s.cli.Decode(ctx, &out, "--read-only", "labels", "show", "--id", id); err != nil {
		return nil, labelsUnsupported(err)
	}
	return chatsOf(out.Associations), nil
}

// chatsOf keeps the chats labeled as a whole; a label on one message only
// does not put its chat in the list.
func chatsOf(associations []labelAssociation) []string {
	chats := []string{}
	for _, a := range associations {
		if a.MessageID == "" {
			chats = append(chats, a.ChatJID)
		}
	}
	return chats
}

// labelKey is how label names compare: WhatsApp puts an invisible direction
// mark before the built-in lists' names (U+200E "Unread").
func labelKey(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	return strings.ToLower(strings.TrimSpace(name))
}

// findLabel picks a label by exact ID, then by name, ignoring case.
func findLabel(labels []waLabel, ref string) (waLabel, error) {
	ref = strings.TrimSpace(ref)
	for _, l := range labels {
		if l.ID == ref {
			return l, nil
		}
	}
	var found []waLabel
	for _, l := range labels {
		if labelKey(l.Name) == labelKey(ref) {
			found = append(found, l)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return waLabel{}, fmt.Errorf("no label is called %q; list_labels shows the labels", ref)
	default:
		return waLabel{}, fmt.Errorf("more than one label is called %q; pass its id", ref)
	}
}

func (s *Server) listLabels(ctx context.Context, a arguments) map[string]any {
	labels, err := s.readLabels(ctx)
	if err != nil {
		return toolError("%v", err)
	}
	note := "labels as this computer has seen them sync; one changed on the phone while it was off may be missing"
	if ref := strings.TrimSpace(a.Label); ref != "" {
		l, err := findLabel(labels, ref)
		if err != nil {
			return toolError("%v", err)
		}
		jids, err := s.labelChats(ctx, l.ID)
		if err != nil {
			return toolError("%v", err)
		}
		chats := make([]map[string]any, 0, len(jids))
		for _, jid := range jids {
			chats = append(chats, map[string]any{"chat_jid": jid, "name": s.index.Names.Name(ctx, jid)})
		}
		return textResult(map[string]any{"label": l, "chats": chats, "count": len(chats), "note": note}, false)
	}
	if chat := strings.TrimSpace(a.ChatJID); chat != "" {
		on := []waLabel{}
		for _, l := range labels {
			jids, err := s.labelChats(ctx, l.ID)
			if err != nil {
				return toolError("%v", err)
			}
			for _, jid := range jids {
				if jid == chat {
					on = append(on, l)
					break
				}
			}
		}
		return textResult(map[string]any{"chat_jid": chat, "labels": on, "note": note}, false)
	}
	return textResult(map[string]any{"labels": labels, "count": len(labels), "note": note}, false)
}

// labelChatArgs is the wacli command that adds or removes a label on a chat.
func labelChatArgs(a arguments) ([]string, error) {
	chat, label := strings.TrimSpace(a.ChatJID), strings.TrimSpace(a.Label)
	if chat == "" {
		return nil, fmt.Errorf("chat_jid is required")
	}
	if label == "" {
		return nil, fmt.Errorf("label is required: its id or its name, as list_labels shows")
	}
	verb := map[string]string{"add": "label", "remove": "unlabel"}[a.Action]
	if verb == "" {
		return nil, fmt.Errorf("action must be add or remove")
	}
	return []string{"chats", verb, "--chat", chat, "--label", label}, nil
}

func (s *Server) labelChat(ctx context.Context, a arguments) map[string]any {
	args, err := labelChatArgs(a)
	if err != nil {
		return toolError("%v", err)
	}
	out, err := s.delegatedOrExclusive(ctx, "label chat", args...)
	if err != nil {
		return toolError("%v", labelsUnsupported(err))
	}
	return textResult(map[string]any{"done": true, "action": a.Action, "chat_jid": a.ChatJID, "result": out}, false)
}

// manageLabelArgs is the wacli command that edits or deletes a label.
// Labels are created on the phone: a new one needs an id no other label on the
// account uses, which the labels this computer saw cannot prove.
func manageLabelArgs(a arguments) ([]string, error) {
	id, name := strings.TrimSpace(a.Label), strings.TrimSpace(a.Name)
	if a.Color != nil && (*a.Color < 0 || *a.Color > 19) {
		return nil, fmt.Errorf("color must be between 0 and 19")
	}
	switch a.Action {
	case "edit":
		if id == "" {
			return nil, fmt.Errorf("label is required: the id of the label to edit")
		}
		if name == "" && a.Color == nil {
			return nil, fmt.Errorf("give a new name, a new color or both")
		}
		args := []string{"labels", "edit", "--id", id}
		if name != "" {
			args = append(args, "--name", name)
		}
		if a.Color != nil {
			args = append(args, "--color", strconv.Itoa(*a.Color))
		}
		return args, nil
	case "delete":
		if id == "" {
			return nil, fmt.Errorf("label is required: the id of the label to delete")
		}
		return []string{"labels", "delete", "--id", id}, nil
	case "create":
		return nil, fmt.Errorf("labels are created on the phone (WhatsApp Business, Labels); after it syncs here, label_chat can use it")
	}
	return nil, fmt.Errorf("action must be edit or delete")
}

func (s *Server) manageLabel(ctx context.Context, a arguments) map[string]any {
	args, err := manageLabelArgs(a)
	if err != nil {
		return toolError("%v", err)
	}
	// Edits take an id: a name could match the wrong label.
	labels, err := s.readLabels(ctx)
	if err != nil {
		return toolError("%v", err)
	}
	var target *waLabel
	for i := range labels {
		if labels[i].ID == strings.TrimSpace(a.Label) {
			target = &labels[i]
		}
	}
	if target == nil {
		return toolError("no label has id %q; list_labels shows the ids", a.Label)
	}
	if a.Action == "delete" && !a.Confirm {
		chats, _ := s.labelChats(ctx, target.ID)
		return textResult(map[string]any{"preview": true, "label": target, "chats_labeled": len(chats),
			"next": "call manage_label again with confirm true to delete it; the chats keep their messages and only lose the label, on the phone too"}, false)
	}
	out, err := s.delegatedOrExclusive(ctx, a.Action+" label", args...)
	if err != nil {
		return toolError("%v", labelsUnsupported(err))
	}
	return textResult(map[string]any{"done": true, "action": a.Action, "result": out}, false)
}
