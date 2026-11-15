package main

import (
	"testing"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func screen(w, h int) runtime.Screen {
	var s runtime.Screen
	s.Size.Width, s.Size.Height = w, h
	return s
}

func TestInsideScreens(t *testing.T) {
	two := []runtime.Screen{screen(1920, 1080), screen(1280, 1024)}
	tests := []struct {
		name    string
		x, y    int
		screens []runtime.Screen
		want    bool
	}{
		{"первый экран", 100, 100, two, true},
		{"второй экран", 2000, 500, two, true},
		{"отрицательные", -10, 50, two, false},
		{"дальше последнего", 3200, 10, two, false},
		{"ниже второго экрана", 2000, 1050, two, false},
		{"нет экранов", 0, 0, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := insideScreens(tt.x, tt.y, tt.screens); got != tt.want {
				t.Errorf("got %v want %v", got, tt.want)
			}
		})
	}
}
