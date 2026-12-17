package handlers

import (
    "context"
    "database/sql"
    "errors"
    "math"
    "net/http"
    "strings"
    "time"

    "github.com/gin-gonic/gin"
)

// OrderHandler menangani CRUD pesanan beserta item pesanan.
type OrderHandler struct{ DB *sql.DB }

// ---------------------------------------------------------------- tipe data

type orderItemRow struct {
    ID        uint    `json:"id"`
    ProductID uint    `json:"product_id"`
    SKU       string  `json:"sku"`
    Name      string  `json:"name"`
    Qty       int     `json:"qty"`
    Price     float64 `json:"price"`
    Subtotal  float64 `json:"subtotal"`
}

type orderRow struct {
    ID          uint           `json:"id"`
    UserID      uint           `json:"user_id"`
    WarehouseID uint           `json:"warehouse_id"`
    Status      string         `json:"status"`
    Total       float64        `json:"total"`
    CreatedAt   time.Time      `json:"created_at"`
    Items       []orderItemRow `json:"items,omitempty"`
}

// orderUserID mengambil pemilik token dari context yang di-set RequireAuth.
func orderUserID(c *gin.Context) (uint, bool) {
    v, exists := c.Get("user_id")
    if !exists {
        fail(c, http.StatusUnauthorized, "token tidak valid")
        return 0, false
    }
    switch id := v.(type) {
    case uint:
        return id, true
    case int:
        return uint(id), true
    case int64:
        return uint(id), true
    case float64:
        return uint(id), true
    default:
        fail(c, http.StatusUnauthorized, "klaim user_id tidak dikenali")
        return 0, false
    }
}

// isAdmin dipakai untuk menentukan cakupan data: admin melihat semua pesanan,
// staff hanya pesanan miliknya sendiri.
func isAdmin(c *gin.Context) bool {
    role, _ := c.Get("role")
    s, _ := role.(string)
    return strings.EqualFold(s, "admin")
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ------------------------------------------------------------------- status

// Status pesanan. Samakan dengan ENUM di migrations/001_init.sql.
const (
    statusPending   = "pending"
    statusConfirmed = "confirmed"
    statusShipped   = "shipped"
    statusDone      = "done"
    statusCancelled = "cancelled"
)

// allowedTransitions membatasi perpindahan status agar pesanan yang sudah
// dikirim tidak bisa dikembalikan ke pending, dsb.
var allowedTransitions = map[string][]string{
    statusPending:   {statusConfirmed, statusCancelled},
    statusConfirmed: {statusShipped, statusCancelled},
    statusShipped:   {statusDone},
    statusDone:      {},
    statusCancelled: {},
}

func canTransition(from, to string) bool {
    for _, s := range allowedTransitions[from] {
        if s == to {
            return true
        }
    }
    return false
}

// ------------------------------------------------------------------- create

type orderItemInput struct {
    ProductID uint `json:"product_id" binding:"required"`
    Qty       int  `json:"qty" binding:"required,gt=0,lte=1000"`
}

type createOrderInput struct {
    WarehouseID uint             `json:"warehouse_id" binding:"required"`
    Items       []orderItemInput `json:"items" binding:"required,min=1,max=50,dive"`
}

// Create mencatat pesanan baru dan mengurangi stok dalam satu transaksi.
// Harga SELALU diambil dari tabel products, tidak pernah dari body request.
func (h *OrderHandler) Create(c *gin.Context) {
    uid, ok := orderUserID(c)
    if !ok {
        return
    }

    var in createOrderInput
    if !bindJSON(c, &in) {
        return
    }

    // Gabungkan baris dengan product_id sama supaya cek stok tidak dobel.
    merged := map[uint]int{}
    order := []uint{}
    for _, it := range in.Items {
        if _, seen := merged[it.ProductID]; !seen {
            order = append(order, it.ProductID)
        }
        merged[it.ProductID] += it.Qty
    }

    ctx := c.Request.Context()

    tx, err := h.DB.BeginTx(ctx, nil)
    if err != nil {
        dbError(c, err)
        return
    }
    defer func() { _ = tx.Rollback() }()

    // Gudang harus ada.
    var whCount uint64
    if err := tx.QueryRowContext(ctx,
        `SELECT COUNT(*) FROM warehouses WHERE id = ?`, in.WarehouseID).Scan(&whCount); err != nil {
        dbError(c, err)
        return
    }
    if whCount == 0 {
        fail(c, http.StatusUnprocessableEntity, "gudang tidak ditemukan")
        return
    }

    items := make([]orderItemRow, 0, len(order))
    var total float64

    for _, pid := range order {
        qty := merged[pid]

        var sku, name string
        var price float64
        err := tx.QueryRowContext(ctx,
            `SELECT sku, name, price FROM products WHERE id = ?`, pid).
            Scan(&sku, &name, &price)
        if errors.Is(err, sql.ErrNoRows) {
            fail(c, http.StatusUnprocessableEntity, "produk tidak ditemukan: "+uintToString(pid))
            return
        }
        if err != nil {
            dbError(c, err)
            return
        }

        // FOR UPDATE mengunci baris stok sampai transaksi selesai, supaya dua
        // pesanan bersamaan tidak bisa menjual stok yang sama.
        var available int
        err = tx.QueryRowContext(ctx,
            `SELECT quantity FROM stocks
             WHERE warehouse_id = ? AND product_id = ? FOR UPDATE`,
            in.WarehouseID, pid).Scan(&available)
        if errors.Is(err, sql.ErrNoRows) {
            fail(c, http.StatusUnprocessableEntity,
                "stok belum tercatat untuk produk "+sku+" di gudang ini")
            return
        }
        if err != nil {
            dbError(c, err)
            return
        }
        if available < qty {
            fail(c, http.StatusUnprocessableEntity,
                "stok "+sku+" tidak cukup (tersedia "+uintToString(uint(available))+")")
            return
        }

        if _, err := tx.ExecContext(ctx,
            `UPDATE stocks SET quantity = quantity - ?
             WHERE warehouse_id = ? AND product_id = ?`,
            qty, in.WarehouseID, pid); err != nil {
            dbError(c, err)
            return
        }

        sub := round2(price * float64(qty))
        total = round2(total + sub)
        items = append(items, orderItemRow{
            ProductID: pid, SKU: sku, Name: name,
            Qty: qty, Price: price, Subtotal: sub,
        })
    }

    res, err := tx.ExecContext(ctx,
        `INSERT INTO orders (user_id, warehouse_id, status, total) VALUES (?, ?, ?, ?)`,
        uid, in.WarehouseID, statusPending, total)
    if err != nil {
        dbError(c, err)
        return
    }
    orderID, _ := res.LastInsertId()

    for i := range items {
        r, err := tx.ExecContext(ctx,
            `INSERT INTO order_items (order_id, product_id, qty, price) VALUES (?, ?, ?, ?)`,
            orderID, items[i].ProductID, items[i].Qty, items[i].Price)
        if err != nil {
            dbError(c, err)
            return
        }
        itemID, _ := r.LastInsertId()
        items[i].ID = uint(itemID)
    }

    if err := tx.Commit(); err != nil {
        dbError(c, err)
        return
    }

    c.JSON(http.StatusCreated, gin.H{"data": orderRow{
        ID:          uint(orderID),
        UserID:      uid,
        WarehouseID: in.WarehouseID,
        Status:      statusPending,
        Total:       total,
        CreatedAt:   time.Now().UTC(),
        Items:       items,
    }})
}

// --------------------------------------------------------------------- list

func (h *OrderHandler) List(c *gin.Context) {
    uid, ok := orderUserID(c)
    if !ok {
        return
    }

    q := `SELECT id, user_id, warehouse_id, status, total, created_at
          FROM orders WHERE 1 = 1`
    args := []any{}

    // Staff hanya melihat pesanannya sendiri; admin melihat semua.
    if !isAdmin(c) {
        q += ` AND user_id = ?`
        args = append(args, uid)
    }
    if s := strings.TrimSpace(c.Query("status")); s != "" {
        q += ` AND status = ?`
        args = append(args, strings.ToLower(s))
    }
    if wh := strings.TrimSpace(c.Query("warehouse_id")); wh != "" {
        q += ` AND warehouse_id = ?`
        args = append(args, wh)
    }
    q += ` ORDER BY id DESC LIMIT 200`

    rows, err := h.DB.QueryContext(c.Request.Context(), q, args...)
    if err != nil {
        dbError(c, err)
        return
    }
    defer rows.Close()

    items := []orderRow{}
    for rows.Next() {
        var o orderRow
        if err := rows.Scan(&o.ID, &o.UserID, &o.WarehouseID,
            &o.Status, &o.Total, &o.CreatedAt); err != nil {
            dbError(c, err)
            return
        }
        items = append(items, o)
    }
    if err := rows.Err(); err != nil {
        dbError(c, err)
        return
    }
    c.JSON(http.StatusOK, gin.H{"data": items})
}

// ---------------------------------------------------------------------- get

func (h *OrderHandler) Get(c *gin.Context) {
    uid, ok := orderUserID(c)
    if !ok {
        return
    }
    id, ok := parseID(c)
    if !ok {
        return
    }

    ctx := c.Request.Context()

    var o orderRow
    err := h.DB.QueryRowContext(ctx,
        `SELECT id, user_id, warehouse_id, status, total, created_at
         FROM orders WHERE id = ?`, id).
        Scan(&o.ID, &o.UserID, &o.WarehouseID, &o.Status, &o.Total, &o.CreatedAt)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }

    // Staff tidak boleh mengintip pesanan orang lain — balas 404, bukan 403,
    // supaya keberadaan pesanan tidak bocor.
    if o.UserID != uid && !isAdmin(c) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }

    rows, err := h.DB.QueryContext(ctx,
        `SELECT oi.id, oi.product_id, COALESCE(p.sku, ''), COALESCE(p.name, ''),
                oi.qty, oi.price
         FROM order_items oi
         LEFT JOIN products p ON p.id = oi.product_id
         WHERE oi.order_id = ?
         ORDER BY oi.id`, id)
    if err != nil {
        dbError(c, err)
        return
    }
    defer rows.Close()

    o.Items = []orderItemRow{}
    for rows.Next() {
        var it orderItemRow
        if err := rows.Scan(&it.ID, &it.ProductID, &it.SKU, &it.Name,
            &it.Qty, &it.Price); err != nil {
            dbError(c, err)
            return
        }
        it.Subtotal = round2(it.Price * float64(it.Qty))
        o.Items = append(o.Items, it)
    }
    if err := rows.Err(); err != nil {
        dbError(c, err)
        return
    }

    c.JSON(http.StatusOK, gin.H{"data": o})
}

// ------------------------------------------------------------- ubah status

type updateStatusInput struct {
    Status string `json:"status" binding:"required,oneof=pending confirmed shipped done cancelled"` //nolint:lll
}

func (h *OrderHandler) UpdateStatus(c *gin.Context) {
    uid, ok := orderUserID(c)
    if !ok {
        return
    }
    id, ok := parseID(c)
    if !ok {
        return
    }

    var in updateStatusInput
    if !bindJSON(c, &in) {
        return
    }
    in.Status = strings.ToLower(strings.TrimSpace(in.Status))

    ctx := c.Request.Context()

    tx, err := h.DB.BeginTx(ctx, nil)
    if err != nil {
        dbError(c, err)
        return
    }
    defer func() { _ = tx.Rollback() }()

    var owner uint
    var current string
    err = tx.QueryRowContext(ctx,
        `SELECT user_id, status FROM orders WHERE id = ? FOR UPDATE`, id).
        Scan(&owner, &current)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }

    // Staff hanya boleh membatalkan pesanannya sendiri yang masih pending.
    if owner != uid && !isAdmin(c) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }
    if !isAdmin(c) && in.Status != statusCancelled {
        fail(c, http.StatusForbidden, "hanya admin yang boleh mengubah status pesanan")
        return
    }

    if in.Status == current {
        fail(c, http.StatusUnprocessableEntity, "status pesanan sudah "+current)
        return
    }
    if !canTransition(current, in.Status) {
        fail(c, http.StatusUnprocessableEntity,
            "status tidak bisa diubah dari "+current+" ke "+in.Status)
        return
    }

    // Pembatalan mengembalikan stok yang tadi dipotong.
    if in.Status == statusCancelled {
        if err := restoreStock(ctx, tx, id); err != nil {
            dbError(c, err)
            return
        }
    }

    if _, err := tx.ExecContext(ctx,
        `UPDATE orders SET status = ? WHERE id = ?`, in.Status, id); err != nil {
        dbError(c, err)
        return
    }
    if err := tx.Commit(); err != nil {
        dbError(c, err)
        return
    }

    c.JSON(http.StatusOK, gin.H{"data": gin.H{
        "id":           id,
        "status":       in.Status,
        "previous":     current,
        "stock_back":   in.Status == statusCancelled,
    }})
}

// ---------------------------------------------------------------- hapus

func (h *OrderHandler) Delete(c *gin.Context) {
    uid, ok := orderUserID(c)
    if !ok {
        return
    }
    id, ok := parseID(c)
    if !ok {
        return
    }

    ctx := c.Request.Context()

    tx, err := h.DB.BeginTx(ctx, nil)
    if err != nil {
        dbError(c, err)
        return
    }
    defer func() { _ = tx.Rollback() }()

    var owner uint
    var status string
    err = tx.QueryRowContext(ctx,
        `SELECT user_id, status FROM orders WHERE id = ? FOR UPDATE`, id).
        Scan(&owner, &status)
    if errors.Is(err, sql.ErrNoRows) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }
    if err != nil {
        dbError(c, err)
        return
    }

    if owner != uid && !isAdmin(c) {
        fail(c, http.StatusNotFound, "pesanan tidak ditemukan")
        return
    }

    // Hanya pesanan yang belum berjalan yang boleh dihapus. Pesanan yang sudah
    // dikirim/diterima disimpan sebagai riwayat.
    if status != statusPending && status != statusCancelled {
        fail(c, http.StatusUnprocessableEntity,
            "hanya pesanan berstatus pending atau cancelled yang boleh dihapus")
        return
    }

    // Kalau masih pending, stok yang terlanjur dipotong dikembalikan dulu.
    if status == statusPending {
        if err := restoreStock(ctx, tx, id); err != nil {
            dbError(c, err)
            return
        }
    }

    if _, err := tx.ExecContext(ctx,
        `DELETE FROM order_items WHERE order_id = ?`, id); err != nil {
        dbError(c, err)
        return
    }
    if _, err := tx.ExecContext(ctx,
        `DELETE FROM orders WHERE id = ?`, id); err != nil {
        dbError(c, err)
        return
    }
    if err := tx.Commit(); err != nil {
        dbError(c, err)
        return
    }

    c.Status(http.StatusNoContent)
}

// ------------------------------------------------------------------ helper

// restoreStock mengembalikan kuantitas setiap item pesanan ke gudang asalnya.
func restoreStock(ctx context.Context, tx *sql.Tx, orderID uint) error {
    var warehouseID uint
    if err := tx.QueryRowContext(context.Background(),
        `SELECT warehouse_id FROM orders WHERE id = ?`, orderID).Scan(&warehouseID); err != nil {
        return err
    }

    rows, err := tx.QueryContext(context.Background(),
        `SELECT product_id, qty FROM order_items WHERE order_id = ?`, orderID)
    if err != nil {
        return err
    }
    defer rows.Close()

    type pair struct {
        pid uint
        qty int
    }
    list := []pair{}
    for rows.Next() {
        var p pair
        if err := rows.Scan(&p.pid, &p.qty); err != nil {
            return err
        }
        list = append(list, p)
    }
    if err := rows.Err(); err != nil {
        return err
    }

    for _, p := range list {
        // UPDATE, bukan INSERT: bila baris stok sudah tidak ada, skip saja.
        if _, err := tx.ExecContext(context.Background(),
            `UPDATE stocks SET quantity = quantity + ?
             WHERE warehouse_id = ? AND product_id = ?`,
            p.qty, warehouseID, p.pid); err != nil {
            return err
        }
    }
    return nil
}

// uintToString menghindari import strconv hanya untuk pesan error.
func uintToString(v uint) string {
    if v == 0 {
        return "0"
    }
    buf := [20]byte{}
    i := len(buf)
    for v > 0 {
        i--
        buf[i] = byte('0' + v%10)
        v /= 10
    }
    return string(buf[i:])
}
