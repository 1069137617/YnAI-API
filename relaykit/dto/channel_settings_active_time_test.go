/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package dto

import (
	"testing"
	"time"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, 11, 5, hour, minute, 0, 0, time.Local)
}

func TestActiveTimeWindowUnsetMeansAlwaysActive(t *testing.T) {
	cases := []ChannelSettings{
		{},
		{ActiveTimeStart: "09:00", ActiveTimeEnd: "12:00"}, // 没开开关，时间段不生效
		{ActiveTimeEnabled: true},                          // 开了开关但没填时间
		{ActiveTimeEnabled: true, ActiveTimeStart: "09:00"},
		{ActiveTimeEnabled: true, ActiveTimeEnd: "12:00"},
	}
	for _, settings := range cases {
		if _, _, ok := settings.ActiveTimeWindow(); ok {
			t.Fatalf("unset window should not be recognized: %+v", settings)
		}
		if !settings.IsActiveAt(at(3, 0)) || !settings.IsActiveAt(at(23, 59)) {
			t.Fatalf("channel without an effective window must be active all day: %+v", settings)
		}
	}
}

func TestActiveTimeWindowBoundaries(t *testing.T) {
	settings := ChannelSettings{ActiveTimeEnabled: true, ActiveTimeStart: "09:00", ActiveTimeEnd: "12:00"}
	if settings.IsActiveAt(at(8, 59)) {
		t.Fatal("08:59 should be outside 09:00-12:00")
	}
	if !settings.IsActiveAt(at(9, 0)) {
		t.Fatal("09:00 should be inside 09:00-12:00")
	}
	if !settings.IsActiveAt(at(11, 59)) {
		t.Fatal("11:59 should be inside 09:00-12:00")
	}
	if settings.IsActiveAt(at(12, 0)) {
		t.Fatal("12:00 is exclusive and should be outside")
	}
}

func TestActiveTimeWindowRejectsInvalidConfig(t *testing.T) {
	cases := []ChannelSettings{
		{ActiveTimeEnabled: true, ActiveTimeStart: "9", ActiveTimeEnd: "12:00"},
		{ActiveTimeEnabled: true, ActiveTimeStart: "09:00", ActiveTimeEnd: "24:00"},
		{ActiveTimeEnabled: true, ActiveTimeStart: "09:60", ActiveTimeEnd: "12:00"},
		{ActiveTimeEnabled: true, ActiveTimeStart: "12:00", ActiveTimeEnd: "09:00"}, // 跨零点不支持
		{ActiveTimeEnabled: true, ActiveTimeStart: "09:00", ActiveTimeEnd: "09:00"},
	}
	for _, settings := range cases {
		if _, _, ok := settings.ActiveTimeWindow(); ok {
			t.Fatalf("invalid or cross-midnight window must be rejected: %+v", settings)
		}
		if !settings.IsActiveAt(at(3, 0)) {
			t.Fatalf("rejected window must fall back to always active: %+v", settings)
		}
	}
}

func TestActiveTimeWindowAcceptsSingleDigitHour(t *testing.T) {
	settings := ChannelSettings{ActiveTimeEnabled: true, ActiveTimeStart: "9:05", ActiveTimeEnd: "10:00"}
	if !settings.IsActiveAt(at(9, 5)) {
		t.Fatal("9:05 should be inside 9:05-10:00")
	}
}
