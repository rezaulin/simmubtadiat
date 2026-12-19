package main

import (
	"strings"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/mubtadiaat/app/config"
	"github.com/mubtadiaat/app/handlers"
	appMiddleware "github.com/mubtadiaat/app/middleware"
	"github.com/mubtadiaat/app/models"
)

// writeJSON encodes v as JSON without HTML-escaping ' (apostrophe).
func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

// limitBody membatasi ukuran request body (anti JSON bomb / upload raksasa).
// 64 MB cukup untuk template Excel dan foto terbesar di aplikasi ini.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
		next.ServeHTTP(w, r)
	})
}

// isScannerPath melaporkan apakah path adalah pola umum bot scanner atau
// berkas internal yang tidak boleh dilayani. Dipakai di catch-all SPA agar
// permintaan seperti /.git/config, /error_log, atau /wp-login.php dibalas 404
// (bukan index.html 28KB yang membuat scanner mengira endpoint itu ada).
func isScannerPath(p string) bool {
	// Dotfile / dotdir: /.git, /.env, /.aws, /.ssh, dst. Aplikasi ini tidak
	// pernah menyajikan path yang salah satu segmennya diawali titik.
	for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
		if strings.HasPrefix(seg, ".") && seg != "" {
			return true
		}
	}

	// Nama berkas scanner umum (tanpa ekstensi, jadi tidak tertangkap
	// pengecekan ekstensi). Dicocokkan pada segmen terakhir.
	base := strings.ToLower(filepath.Base(p))
	switch base {
	case "error_log", "error.log", "debug.log", "access.log",
		"wp-login", "wp-admin", "wp-config", "xmlrpc",
		"config", "credentials", "id_rsa", "authorized_keys",
		"phpinfo", "info", "server-status", "shell", "cmd",
		"backup", "dump", "database", "db":
		return true
	}

	return false
}

func main() {
	// Initialize Database
	config.ConnectDB()

	// Cache landing (subdomain -> slug, settings situs): muat saat boot,
	// refresh tiap 5 menit, dan setelah admin menyimpan.
	models.RefreshLandingCache()
	go func() {
		for range time.Tick(5 * time.Minute) {
			models.RefreshLandingCache()
		}
	}()

	r := chi.NewRouter()

	r.Use(appMiddleware.SecurityHeaders)
	r.Use(limitBody)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Landing CMS: routing berdasarkan Host header (subdomain section).
	// v1: apex tetap melayani SIM; app.<apex> = SIM (target APK native);
	// <slug>.<apex>/ = halaman CMS section; <slug>.<apex>/aset -> static.
	landingApex := os.Getenv("LANDING_APEX_DOMAIN")
	if landingApex == "" {
		landingApex = "reviewtechno.me"
	}
	handlers.SetLandingApex(landingApex)
	r.Use(appMiddleware.HostRouter(landingApex, models.LookupSubdomain, handlers.ServeSectionBySubdomain, handlers.LandingHome))

	// NoCache Middleware to prevent browser caching API responses
	noCache := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			next.ServeHTTP(w, r)
		})
	}

	// API Routes
	r.Route("/api", func(r chi.Router) {
		r.Use(noCache)
		r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("OK"))
		})
		// Identitas aplikasi (publik, tanpa auth): nama aplikasi tampil
		// di halaman login/splash sebelum pengguna masuk.
		r.Get("/app-info", handlers.GetAppInfo)
		// Landing CMS - publik (tanpa auth)
		r.Get("/landing/sections", handlers.APILandingSections)
		r.Get("/landing/settings", handlers.APILandingSettings)
		r.Get("/landing/news", handlers.APILandingNews)
		r.Get("/landing/news/{slug}", handlers.APILandingNewsDetail)
		// Public Routes (rate limited)
		r.Group(func(r chi.Router) {
			r.Use(appMiddleware.RateLimitLogin)
			r.Post("/login", handlers.Login)
			r.Post("/login-wali", handlers.LoginWali)
		})
		// Protected Routes
		r.Group(func(r chi.Router) {
			r.Use(appMiddleware.RequireAuth)
			r.Use(appMiddleware.ActivityLog)
			r.Use(appMiddleware.CSRFProtect)

			// Logout wajib lewat CSRF — sebelumnya di luar group (CSRF logout).
			r.Post("/logout", handlers.Logout)
			// Can change password without RequirePasswordChanged middleware blocking it
			r.Post("/change-password", handlers.ChangePassword)

			r.Group(func(r chi.Router) {
				r.Use(appMiddleware.RequirePasswordChanged)

				// Route per domain dipisah dari main.go ke routes_<domain>.go
				// (package yang sama) supaya gampang dilacak saat debugging:
				// cari nama file = cari domain fiturnya.
				registerAuthRoutes(r)
				registerAkademikRoutes(r)
				registerSantriRoutes(r)
				registerPengajarRoutes(r)
				registerAbsensiRoutes(r)
				registerPenilaianRoutes(r)
				registerCatatanRoutes(r)
				registerAlumniRoutes(r)
				registerUtilRoutes(r)
				registerLandingRoutes(r)
			}) // <-- Close r.Group for RequirePasswordChanged
		})
	}) // <-- Close /api route

	// Landing CMS - halaman publik (HTML server-rendered).
	// /landing = pratinjau beranda (hero + daftar section + footer);
	// /p/{slug} = URL kanonik section (subdomain adalah alias).
	r.Get("/landing", handlers.LandingHome)
	r.Get("/p/{slug}", handlers.ServeSectionBySlug)
	// Berita pesantren: daftar + detail (portal, server-rendered).
	r.Get("/berita", handlers.NewsIndex)
	r.Get("/berita/{slug}", handlers.NewsDetail)

	// Serve Static Files (Frontend)
	workDir, _ := os.Getwd()
	filesDir := filepath.Join(workDir, "public", "dist")

	// Create a catch-all route to serve static files or fallback to index.html for SPA routing
	r.Get("/*", func(w http.ResponseWriter, r *http.Request) {
		filePath := filepath.Join(filesDir, r.URL.Path)

		// If requesting HTML, the service worker, or the root path, prevent
		// browser/CDN caching so new builds are immediately visible.
		// Also apply to hashed JS/CSS assets — Vite content-hash filenames
		// already bust caches, but Cloudflare's default max-age=14400 can
		// still serve stale bundles.  no-cache lets CF revalidate on every
		// request while still allowing the browser to use local copy when
		// the server responds 304.
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		// Kebijakan cache berlapis (perf-audit 2026-10-27: navigasi antar
		// halaman mengunduh ulang ~1MB karena semua berkas no-cache). Detail:
		//  - /assets/*.js|*.css : nama ber-hash (Vite) -> cache 1 tahun immutable
		//  - gambar/ikon/font   -> cache 7 hari (ganti gambar = ganti nama/purge CF)
		//  - HTML, /sw.js, root, fallback SPA -> tetap no-cache (menu dan hak
		//    akses per peran tertulis di HTML; harus selalu segar)
		ext := strings.ToLower(filepath.Ext(r.URL.Path))
		isHashedAsset := strings.HasPrefix(r.URL.Path, "/assets/") &&
			(ext == ".js" || ext == ".css")
		isBinaryAsset := ext == ".jpg" || ext == ".jpeg" || ext == ".png" ||
			ext == ".webp" || ext == ".svg" || ext == ".ico" ||
			ext == ".woff" || ext == ".woff2" || ext == ".ttf" || ext == ".otf" ||
			ext == ".mp4"

		switch {
		case isHashedAsset:
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			w.Header().Del("Pragma")
			w.Header().Del("Expires")
		case isBinaryAsset:
			w.Header().Set("Cache-Control", "public, max-age=604800")
			w.Header().Del("Pragma")
			w.Header().Del("Expires")
		default:
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}

		// Root path selalu layani SPA (index.html).
		if r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			http.ServeFile(w, r, filepath.Join(filesDir, "index.html"))
			return
		}

		// Pola bot scanner / berkas internal -> 404 langsung, sebelum
		// fallback SPA. Cegah /.git/config, /error_log, /wp-login.php
		// dibalas index.html 28KB (boros bandwidth + false positive).
		if isScannerPath(r.URL.Path) {
			http.NotFound(w, r)
			return
		}

		// Panel landing (/landing.html) hanya untuk user login. Shell-nya
		// statis tanpa data (API tetap 401), tapi jangan disajikan ke anonim
		// maupun bot scanner — arahkan ke halaman login.
		if r.URL.Path == "/landing.html" {
			if _, cerr := r.Cookie("session_id"); cerr != nil {
				http.Redirect(w, r, "/login.html", http.StatusFound)
				return
			}
		}

		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			// Berkas fisik tidak ada. Bedakan dua kasus:
			//
			//  1. Path TANPA ekstensi (mis. /santri, /penilaian) -> route SPA.
			//     Layani index.html supaya router sisi klien menanganinya.
			//
			//  2. Path DENGAN ekstensi (mis. /admin/config.php, /.env,
			//     /_layouts/15/error.aspx, /robots.txt, /favicon.ico) -> bukan
			//     route SPA. Balas 404 kosong. Sebelumnya semua path ini
			//     dibalas 200 + index.html 28KB sehingga bot scanner mengira
			//     endpoint ada dan terus membanjiri server (boros bandwidth).
			if ext == "" {
				w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
				w.Header().Set("Pragma", "no-cache")
				w.Header().Set("Expires", "0")
				http.ServeFile(w, r, filepath.Join(filesDir, "index.html"))
				return
			}
			http.NotFound(w, r)
			return
		}

		// Tolak directory listing (audit 9 Nov 2026): http.FileServer
		// menampilkan daftar berkas untuk direktori tanpa index.html, jadi
		// /uploads/landing/ dan /media/landing/ bisa diintip lewat browser.
		// Direktori yang punya index.html (root SPA) tetap dilayani normal.
		if fi, ferr := os.Stat(filePath); ferr == nil && fi.IsDir() {
			if _, ierr := os.Stat(filepath.Join(filePath, "index.html")); ierr != nil {
				http.NotFound(w, r)
				return
			}
		}

		http.FileServer(http.Dir(filesDir)).ServeHTTP(w, r)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Pembersih session kadaluarsa — jalan saat start + tiap 6 jam (temuan
	// audit 2026-10-11: 716 dari 723 baris sessionsExpired menumpuk karena
	// hapusnya cuma terjadi saat user itu login lagi).
	bersihkanSession := func() {
		res, err := config.DB.Exec(context.Background(),
			`DELETE FROM sessions WHERE expired_at < now()`)
		if err != nil {
			log.Printf("[SESSION-CLEANUP] gagal: %v", err)
			return
		}
		if n := res.RowsAffected(); n > 0 {
			log.Printf("[SESSION-CLEANUP] %d sesi kadaluarsa dihapus", n)
		}
	}
	bersihkanSession()
	go func() {
		for range time.Tick(6 * time.Hour) {
			bersihkanSession()
		}
	}()

	log.Printf("Server is running on port %s", port)
	// Benteng: timeout koneksi + batas ukuran body (27 Okt 2026)
	// Cegah Slowloris (koneksi lambat memakan sumber) dan body raksasa (JSON bomb).
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,  	// header lambat = putus cepat
		ReadTimeout:       60 * time.Second,  	// upload 64MB masih muat di jaringan biasa
		WriteTimeout:      60 * time.Second,  	// respon tidak menggantung
		IdleTimeout:       120 * time.Second, 	// keep-alive rproxy tetap dihidupkan
		MaxHeaderBytes:    1 << 20,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
