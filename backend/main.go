package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "modernc.org/sqlite"
	"github.com/xuri/excelize/v2"
)

// DataRecord 数据记录结构
type DataRecord struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Category  string    `json:"category"`
	Value     float64   `json:"value"`
	Date      string    `json:"date"`
	CreatedAt time.Time `json:"created_at"`
}

// StatsResult 统计结果
type StatsResult struct {
	TotalCount int     `json:"total_count"`
	TotalSum   float64 `json:"total_sum"`
	Average    float64 `json:"average"`
	Max        float64 `json:"max"`
	Min        float64 `json:"min"`
}

// CategoryStat 分类统计
type CategoryStat struct {
	Category string  `json:"category"`
	Count    int     `json:"count"`
	Sum      float64 `json:"sum"`
}

// alertThresholds 告警阈值设计（呼应简历里的 iot-alert-system 告警系统）
// 键=传感器类型（=category），值=超过该数值视为告警
// 0=正常 1=警告（>warning）2=严重（>critical）
var alertThresholds = map[string]struct {
	Warning  float64
	Critical float64
	Unit     string
}{
	"温度": {Warning: 30, Critical: 35, Unit: "°C"},
	"湿度": {Warning: 60, Critical: 70, Unit: "%"},
	"光照": {Warning: 800, Critical: 1000, Unit: "lux"},
	"噪声": {Warning: 60, Critical: 70, Unit: "dB"},
	"CO2":  {Warning: 800, Critical: 1000, Unit: "ppm"},
	"PM2.5": {Warning: 100, Critical: 150, Unit: "µg/m³"},
}

// computeAlertLevel 根据 value 和 category 计算告警级别
// 返回 0=正常 1=警告 2=严重
func computeAlertLevel(category string, value float64) int {
	t, ok := alertThresholds[category]
	if !ok {
		return 0
	}
	if value >= t.Critical {
		return 2
	}
	if value >= t.Warning {
		return 1
	}
	return 0
}

// enrichAlert 计算单条记录的告警信息（不修改原记录）
func enrichAlert(rec DataRecord) DataRecord {
	level := computeAlertLevel(rec.Category, rec.Value)
	// 把告警级别塞进 Name 字段的前缀标识会污染数据，改用结构体扩展
	// 简单做法：把告警级别放到 CreatedAt 字段附近的扩展方式 => 这里返回一个新结构体
	// 实际通过把 records 包装成 map 在 API 层返回
	_ = level
	return rec
}

// GetAlertList 内部使用：构造一个带告警字段的对外结构体
type RecordWithAlert struct {
	DataRecord
	AlertLevel int    `json:"alert_level"` // 0=正常 1=警告 2=严重
	AlertText  string `json:"alert_text"`  // "正常"/"警告"/"严重"
	Threshold  string `json:"threshold"`   // 当前类别的阈值描述
	Unit       string `json:"unit"`        // 单位
}

// toRecordWithAlert 把 DataRecord 包装成带告警字段的对外结构
func toRecordWithAlert(rec DataRecord) RecordWithAlert {
	level := computeAlertLevel(rec.Category, rec.Value)
	text := "正常"
	if level == 1 {
		text = "警告"
	} else if level == 2 {
		text = "严重"
	}
	unit := ""
	th := ""
	if t, ok := alertThresholds[rec.Category]; ok {
		unit = t.Unit
		th = fmt.Sprintf("警告≥%g%s 严重≥%g%s", t.Warning, t.Unit, t.Critical, t.Unit)
	}
	return RecordWithAlert{
		DataRecord: rec,
		AlertLevel: level,
		AlertText:  text,
		Threshold:  th,
		Unit:       unit,
	}
}

var db *sql.DB

func main() {
	var err error
	// 初始化SQLite数据库
	db, err = sql.Open("sqlite", "./data_insight.db")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// 创建表
	createTable()

	// 设置Gin路由
	r := gin.Default()
	
	// 允许跨域
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// API路由
	api := r.Group("/api")
	{
		api.POST("/upload", handleUpload)
		api.GET("/records", getRecords)
		api.GET("/stats", getStats)
		api.GET("/category-stats", getCategoryStats)
		api.GET("/alerts", getAlerts)
		api.GET("/alert-stats", getAlertStats)
		api.DELETE("/records/:id", deleteRecord)
	}

	// 托管前端页面（直接访问 http://localhost:8080 即可打开数据看板）
	// 使用基于可执行文件目录的绝对路径，避免依赖启动工作目录
	exePath, err := os.Executable()
	if err != nil {
		log.Fatalf("获取可执行文件路径失败: %v", err)
	}
	exeDir := filepath.Dir(exePath)
	frontendFile := filepath.Join(exeDir, "..", "frontend", "index.html")
	r.StaticFile("/", frontendFile)

	fmt.Println("🚀 数据洞察平台后端服务启动成功！")
	fmt.Println("📡 服务地址: http://localhost:8080")
	r.Run(":8080")
}

// 创建数据表
func createTable() {
	sql := `CREATE TABLE IF NOT EXISTS data_records (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		category TEXT NOT NULL,
		value REAL NOT NULL,
		date TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`
	_, err := db.Exec(sql)
	if err != nil {
		log.Fatal(err)
	}
}

// 处理文件上传
func handleUpload(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "获取文件失败"})
		return
	}
	defer file.Close()

	filename := header.Filename
	var records []DataRecord

	// 根据文件类型解析
	if strings.HasSuffix(filename, ".csv") {
		records, err = parseCSV(file)
	} else if strings.HasSuffix(filename, ".xlsx") || strings.HasSuffix(filename, ".xls") {
		records, err = parseExcel(file)
	} else if strings.HasSuffix(filename, ".json") {
		records, err = parseJSON(file)
	} else {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的文件格式，请上传CSV/Excel/JSON文件"})
		return
	}

	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "解析文件失败: " + err.Error()})
		return
	}

	// 批量插入数据
	insertedCount, err := batchInsert(records)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存数据失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "上传成功",
		"count":   insertedCount,
	})
}

// 解析CSV文件
func parseCSV(file io.Reader) ([]DataRecord, error) {
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1 // 允许变长字段
	
	// 读取表头（去除可能存在的 UTF-8 BOM）
	headers, err := reader.Read()
	if err != nil {
		return nil, err
	}
	for i, h := range headers {
		headers[i] = strings.TrimPrefix(h, "\ufeff")
	}

	// 找到列索引
	nameIdx, categoryIdx, valueIdx, dateIdx := -1, -1, -1, -1
	for i, h := range headers {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "name", "名称", "姓名":
			nameIdx = i
		case "category", "类别", "分类":
			categoryIdx = i
		case "value", "数值", "金额", "销量":
			valueIdx = i
		case "date", "日期", "时间":
			dateIdx = i
		}
	}

	var records []DataRecord
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}

		record := DataRecord{}
		if nameIdx >= 0 && nameIdx < len(row) {
			record.Name = strings.TrimSpace(row[nameIdx])
		}
		if categoryIdx >= 0 && categoryIdx < len(row) {
			record.Category = strings.TrimSpace(row[categoryIdx])
		}
		if valueIdx >= 0 && valueIdx < len(row) {
			val, _ := strconv.ParseFloat(strings.TrimSpace(row[valueIdx]), 64)
			record.Value = val
		}
		if dateIdx >= 0 && dateIdx < len(row) {
			record.Date = strings.TrimSpace(row[dateIdx])
		} else {
			record.Date = time.Now().Format("2006-01-02")
		}

		if record.Name != "" {
			records = append(records, record)
		}
	}

	return records, nil
}

// 解析Excel文件
func parseExcel(file io.Reader) ([]DataRecord, error) {
	// 读取文件内容到内存
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	f, err := excelize.OpenReader(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// 获取第一个工作表
	sheetName := f.GetSheetName(0)
	rows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, err
	}

	if len(rows) < 2 {
		return nil, fmt.Errorf("Excel文件数据不足")
	}

	// 解析表头
	headers := rows[0]
	nameIdx, categoryIdx, valueIdx, dateIdx := -1, -1, -1, -1
	for i, h := range headers {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "name", "名称", "姓名":
			nameIdx = i
		case "category", "类别", "分类":
			categoryIdx = i
		case "value", "数值", "金额", "销量":
			valueIdx = i
		case "date", "日期", "时间":
			dateIdx = i
		}
	}

	var records []DataRecord
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		record := DataRecord{}
		
		if nameIdx >= 0 && nameIdx < len(row) {
			record.Name = strings.TrimSpace(row[nameIdx])
		}
		if categoryIdx >= 0 && categoryIdx < len(row) {
			record.Category = strings.TrimSpace(row[categoryIdx])
		}
		if valueIdx >= 0 && valueIdx < len(row) {
			val, _ := strconv.ParseFloat(strings.TrimSpace(row[valueIdx]), 64)
			record.Value = val
		}
		if dateIdx >= 0 && dateIdx < len(row) {
			record.Date = strings.TrimSpace(row[dateIdx])
		} else {
			record.Date = time.Now().Format("2006-01-02")
		}

		if record.Name != "" {
			records = append(records, record)
		}
	}

	return records, nil
}

// 解析JSON文件
func parseJSON(file io.Reader) ([]DataRecord, error) {
	var records []DataRecord

	// 先读取全部内容到内存，便于多次 decode
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	// 去除可能的 UTF-8 BOM
	text := strings.TrimPrefix(string(data), "\ufeff")

	// 尝试解析为数组
	decoder := json.NewDecoder(strings.NewReader(text))
	err = decoder.Decode(&records)
	if err != nil {
		// 尝试解析为对象格式 { "data": [...] }
		var obj map[string]interface{}
		decoder = json.NewDecoder(strings.NewReader(text))
		err = decoder.Decode(&obj)
		if err != nil {
			return nil, err
		}

		if arr, ok := obj["data"].([]interface{}); ok {
			for _, item := range arr {
				if m, ok := item.(map[string]interface{}); ok {
					record := DataRecord{}
					if v, ok := m["name"].(string); ok {
						record.Name = v
					}
					if v, ok := m["category"].(string); ok {
						record.Category = v
					}
					if v, ok := m["value"].(float64); ok {
						record.Value = v
					}
					if v, ok := m["date"].(string); ok {
						record.Date = v
					}
					if record.Name != "" {
						records = append(records, record)
					}
				}
			}
		}

		_ = obj
		if len(records) == 0 {
			return nil, fmt.Errorf("无法解析JSON数据格式")
		}
	}

	return records, nil
}

// 批量插入数据
func batchInsert(records []DataRecord) (int, error) {
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare("INSERT INTO data_records (name, category, value, date) VALUES (?, ?, ?, ?)")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for _, r := range records {
		_, err := stmt.Exec(r.Name, r.Category, r.Value, r.Date)
		if err == nil {
			count++
		}
	}

	err = tx.Commit()
	if err != nil {
		return 0, err
	}

	return count, nil
}

// 获取数据记录
func getRecords(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	category := c.Query("category")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	offset := (page - 1) * pageSize

	var query string
	var args []interface{}

	if category != "" {
		query = "SELECT id, name, category, value, date, created_at FROM data_records WHERE category = ? ORDER BY id DESC LIMIT ? OFFSET ?"
		args = []interface{}{category, pageSize, offset}
	} else {
		query = "SELECT id, name, category, value, date, created_at FROM data_records ORDER BY id DESC LIMIT ? OFFSET ?"
		args = []interface{}{pageSize, offset}
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	var records []RecordWithAlert
	for rows.Next() {
		var r DataRecord
		err := rows.Scan(&r.ID, &r.Name, &r.Category, &r.Value, &r.Date, &r.CreatedAt)
		if err != nil {
			continue
		}
		records = append(records, toRecordWithAlert(r))
	}

	// 获取总数
	var total int
	if category != "" {
		db.QueryRow("SELECT COUNT(*) FROM data_records WHERE category = ?", category).Scan(&total)
	} else {
		db.QueryRow("SELECT COUNT(*) FROM data_records").Scan(&total)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":     records,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	})
}

// getAlerts 只返回告警记录（alert_level >= 1）
func getAlerts(c *gin.Context) {
	rows, err := db.Query(`
		SELECT id, name, category, value, date, created_at 
		FROM data_records 
		ORDER BY id DESC
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	var alerts []RecordWithAlert
	for rows.Next() {
		var r DataRecord
		err := rows.Scan(&r.ID, &r.Name, &r.Category, &r.Value, &r.Date, &r.CreatedAt)
		if err != nil {
			continue
		}
		wrapped := toRecordWithAlert(r)
		if wrapped.AlertLevel >= 1 {
			alerts = append(alerts, wrapped)
		}
	}

	// 统计严重告警数
	criticalCount := 0
	warningCount := 0
	for _, a := range alerts {
		if a.AlertLevel == 2 {
			criticalCount++
		} else if a.AlertLevel == 1 {
			warningCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"data":          alerts,
		"total":         len(alerts),
		"warning_count": warningCount,
		"critical_count": criticalCount,
	})
}

// getAlertStats 告警统计（前端顶部告警卡片用）
func getAlertStats(c *gin.Context) {
	rows, err := db.Query(`
		SELECT category, value, name, date FROM data_records
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询失败"})
		return
	}
	defer rows.Close()

	warningCount := 0
	criticalCount := 0
	for rows.Next() {
		var cat string
		var val float64
		var name, date string
		if err := rows.Scan(&cat, &val, &name, &date); err != nil {
			continue
		}
		level := computeAlertLevel(cat, val)
		if level == 2 {
			criticalCount++
		} else if level == 1 {
			warningCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"warning_count":  warningCount,
		"critical_count": criticalCount,
		"total_alerts":   warningCount + criticalCount,
	})
}

// 获取统计数据
func getStats(c *gin.Context) {
	var result StatsResult
	
	err := db.QueryRow(`
		SELECT 
			COUNT(*),
			COALESCE(SUM(value), 0),
			COALESCE(AVG(value), 0),
			COALESCE(MAX(value), 0),
			COALESCE(MIN(value), 0)
		FROM data_records
	`).Scan(&result.TotalCount, &result.TotalSum, &result.Average, &result.Max, &result.Min)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "统计失败"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// 获取分类统计
func getCategoryStats(c *gin.Context) {
	rows, err := db.Query(`
		SELECT category, COUNT(*), SUM(value) 
		FROM data_records 
		GROUP BY category 
		ORDER BY SUM(value) DESC
	`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "统计失败"})
		return
	}
	defer rows.Close()

	var stats []CategoryStat
	for rows.Next() {
		var s CategoryStat
		err := rows.Scan(&s.Category, &s.Count, &s.Sum)
		if err != nil {
			continue
		}
		stats = append(stats, s)
	}

	c.JSON(http.StatusOK, stats)
}

// 删除记录
func deleteRecord(c *gin.Context) {
	id := c.Param("id")
	_, err := db.Exec("DELETE FROM data_records WHERE id = ?", id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}
