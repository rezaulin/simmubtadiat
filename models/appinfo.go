package models

import (
	"context"
	"strings"

	"github.com/mubtadiaat/app/config"
)

// Default identitas aplikasi — fallback bila baris settings belum ada
// (mis. DB baru yang belum menjalankan migrasi 065_app_name.sql).
const (
	DefaultAppName     = "SMART"
	DefaultAppLongName = "Sistem Manajemen Terpadu Mubtadiat"
	DefaultAppSub      = "Sistem Manajemen Terpadu"
)

// AppInfo = identitas aplikasi yang tampil ke pengguna.
// Satu sumber: tabel settings (key app_name / app_long_name / app_sub).
type AppInfo struct {
	AppName     string `json:"app_name"`
	AppLongName string `json:"app_long_name"`
	AppSub      string `json:"app_sub"`
	AppFull     string `json:"app_full"`
}

// GetAppInfo membaca nama aplikasi dari tabel settings.
// Nilai kosong/tidak ada -> pakai default, jadi endpoint selalu
// mengembalikan identitas yang bisa dipakai frontend.
func GetAppInfo(ctx context.Context) AppInfo {
	info := AppInfo{
		AppName:     DefaultAppName,
		AppLongName: DefaultAppLongName,
		AppSub:      DefaultAppSub,
	}

	rows, err := config.DB.Query(ctx,
		`SELECT key, value FROM settings WHERE key IN ('app_name','app_long_name','app_sub')`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				continue
			}
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			switch k {
			case "app_name":
				info.AppName = v
			case "app_long_name":
				info.AppLongName = v
			case "app_sub":
				info.AppSub = v
			}
		}
	}

	info.AppFull = info.AppName + " (" + info.AppLongName + ")"
	return info
}
