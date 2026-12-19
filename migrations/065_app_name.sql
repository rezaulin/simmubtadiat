-- 065_app_name.sql
-- Identitas aplikasi terpusat (permintaan owner 2026-12-19):
-- nama aplikasi menjadi SMART (Sistem Manajemen Terpadu Mubtadiat).
--
-- Sebelumnya nama aplikasi DI-HARDCODE di 20 file HTML + manifest + JS
-- (ganti nama = patch puluhan file + rebuild). Mulai migrasi ini nama
-- disimpan di tabel settings dan dibaca lewat GET /api/app-info
-- (publik, dipakai halaman login sebelum auth).
--
-- Idempoten: ON CONFLICT DO NOTHING -> nilai yang sudah diubah pimpinan
-- dari panel Pengaturan TIDAK ditimpa saat container restart.
INSERT INTO settings (key, value) VALUES
  ('app_name',      'SMART'),
  ('app_long_name', 'Sistem Manajemen Terpadu Mubtadiat'),
  ('app_sub',       'Sistem Manajemen Terpadu')
ON CONFLICT (key) DO NOTHING;
