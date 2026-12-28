package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"yy/internal/remoteclient"
)

// sessionGroup is one day of the chat list: the heading the phone shows
// above the chats last updated that day, and those chats in the order the
// desktop listed them.
type sessionGroup struct {
	Key   string // the day as 2006-01-02 in the phone's time zone; empty when unknown
	Label string // 今天, 昨天, 12月27日, 2025年12月31日, or 更早
	Items []remoteclient.Session
}

// groupSessions groups the chats by the day they were last updated: the
// newest day first, chats without a readable date last under 更早, and the
// desktop's order kept inside a day.
func groupSessions(ss []remoteclient.Session, now time.Time) []sessionGroup {
	at := map[string]int{}
	var groups []sessionGroup
	for _, s := range ss {
		key := sessionDayKey(s.Updated, now)
		i, ok := at[key]
		if !ok {
			i = len(groups)
			at[key] = i
			groups = append(groups, sessionGroup{Key: key, Label: dayLabel(key, now)})
		}
		groups[i].Items = append(groups[i].Items, s)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].Key == "" || groups[j].Key == "" {
			return groups[j].Key == "" && groups[i].Key != ""
		}
		return groups[i].Key > groups[j].Key
	})
	return groups
}

// sessionDayKey is the day a chat's updated time falls on, as the phone
// reads it. The desktop writes "2006-01-02 15:04" in its own local time,
// which for a phone beside it is the same day; a chat with no readable time
// gets "".
func sessionDayKey(updated string, now time.Time) string {
	s := strings.TrimSpace(updated)
	if s == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, now.Location()); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

// dayLabel names a day heading: 今天 and 昨天 by the phone's calendar, then
// the month and day (with the year when it is another year), and 更早 for
// chats with no readable date.
func dayLabel(key string, now time.Time) string {
	if key == "" {
		return "更早"
	}
	day, err := time.ParseInLocation("2006-01-02", key, now.Location())
	if err != nil {
		return "更早"
	}
	switch key {
	case now.Format("2006-01-02"):
		return "今天"
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		return "昨天"
	}
	if day.Year() == now.Year() {
		return fmt.Sprintf("%d月%d日", int(day.Month()), day.Day())
	}
	return fmt.Sprintf("%d年%d月%d日", day.Year(), int(day.Month()), day.Day())
}

// toggleSessionGroup folds or unfolds one day of the chat list. The fold
// lives in memory for as long as the app runs; a quiet refresh keeps it.
func (a *app) toggleSessionGroup(key string) {
	cur := a.foldedGroups.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k := range cur {
		next[k] = true
	}
	if cur[key] {
		delete(next, key)
	} else {
		next[key] = true
	}
	a.foldedGroups.Set(next)
}
