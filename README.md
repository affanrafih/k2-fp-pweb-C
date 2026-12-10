# Furnilog

Furnilog adalah aplikasi web sederhana untuk logistik perabotan (seperti IKEA) yang dibuat dengan Golang. Aplikasi ini mencatat produk, stok di gudang, dan pesanan. Proyek ini dikerjakan oleh 3 orang dalam satu repository sebagai final project mata kuliah Pemrograman Web, dengan fokus: user management (login dan role), CRUD tabel relasional, pembacaan API eksternal, API yang aman, dan security hardening.

## Tech Stack

- Bahasa: Go
- Framework: ...
- Database: MySQL atau PostgreSQL
- Autentikasi: ...

## Pembagian Pengerjaan

| Anggota | Bagian | Keterangan |
|---|---|---|
| Anggota 1 | Login dan Role + Produk | Register, login, role admin dan staff; CRUD produk dan kategori |
| Anggota 2 | Gudang dan Stok | CRUD gudang dan stok barang |
| Anggota 3 | Pesanan | CRUD pesanan dan item pesanan |

Login dan role adalah fondasi yang dipakai semua fitur dan tidak dihitung sebagai fitur anggota. Karena itu, setiap anggota tetap mengerjakan satu fitur yang memenuhi empat kriteria di bawah ini.

## Kriteria Fitur Tiap Anggota

| Kriteria | Anggota 1 (Produk) | Anggota 2 (Gudang dan Stok) | Anggota 3 (Pesanan) |
|---|---|---|---|
| CRUD tabel relasional | produk dan kategori | gudang dan stok | pesanan dan item pesanan |
| Membaca API eksternal | kurs mata uang | peta/geocoding lokasi gudang | ongkos kirim |
| API aman | .. | ... | ... |
| Security hardening | validasi input, prepared statement | rate limiting, sanitasi input | security headers, CORS |

API eksternal di atas masih usulan dan bisa disesuaikan.

## Rencana Pengerjaan

1. Setup repository, database, dan fitur login.
2. Tiap anggota mengerjakan bagiannya di branch masing-masing.
3. Menggabungkan semua fitur dan menguji keamanan.
4. Melengkapi dokumentasi.


## Anggota Tim

| Nama | Bagian |
|---|---|
| Aditya Hariyadi Tjujitno | Login dan Role + Produk |
| Raihan Ahmad Farraszaki | Gudang dan Stok |
| Affan Rafi Habibie | Pesanan |

## Login

- Buka `http://localhost:8080/` untuk halaman login.
- Endpoint login: `POST /api/login` dengan JSON `{"email":"...","password":"..."}`.
- Endpoint gudang dan stok membutuhkan header `Authorization: Bearer <token>`.
- Password pada tabel `users` harus disimpan menggunakan bcrypt; jangan menyimpan password plaintext.
- Atur `JWT_SECRET` dengan nilai acak minimal 32 karakter sebelum menjalankan server.
- Halaman login menyimpan token pada `sessionStorage`. Untuk aplikasi frontend lanjutan, kirim token tersebut sebagai Bearer token pada setiap request API.
