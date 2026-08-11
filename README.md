# 📊 数据洞察平台 Data Insight Platform

一个完整的数据处理与可视化演示平台，用于**求职作品展示**。突出全栈开发能力（Go 后端 + Vue3 前端）与数据可视化技术。

> 本项目为「河北小度信息科技有限公司 - 技术开发岗」求职定制 Demo，紧扣其「数据处理」业务方向。

---

## ✨ 项目亮点

- **后端**：Go + Gin + SQLite（纯 Go 实现，**无需 CGO / GCC**，Windows 直接编译运行）
- **前端**：Vue 3 + ECharts 5 + Element Plus（CDN 引入，**零构建工具**，开箱即用）
- **多格式数据接入**：CSV / Excel (.xlsx) / JSON
- **统计计算**：总数、总和、均值、最大/最小值
- **可视化**：饼图（占比）、柱状图（分类对比）
- **数据管理**：分页浏览、分类筛选、单条删除
- **零配置部署**：SQLite 单文件自动建表，单 exe 启动
- **代码清晰**：完整中文注释，适合阅读与面试讲解

---

## 📁 项目结构

```
data-insight-platform/
├── backend/
│   ├── main.go          # 全部后端逻辑（路由/解析/统计/查询）
│   ├── go.mod / go.sum  # Go 依赖（gin + excelize + modernc/sqlite）
│   └── (编译生成 data_insight.db 数据库文件)
├── frontend/
│   └── index.html       # 单页前端（Vue3 + ECharts + Element Plus）
├── sample-data/
│   └── sample.csv       # 示例销售数据（30 条，可直接上传演示）
├── dist/
│   └── data-insight-server.exe   # 已编译后端（Windows）
└── README.md
```

---

## 🚀 快速开始

### 方式一：直接运行（最简单，推荐）

```powershell
cd data-insight-platform
.\dist\data-insight-server.exe
```

然后浏览器打开：**http://localhost:8080**

> 服务启动后会自动打开数据看板首页。点击「上传」按钮，选择 `sample-data/sample.csv` 即可看到完整效果。

### 方式二：从源码运行（需 Go 1.22+）

```powershell
cd data-insight-platform\backend
go run .
```

浏览器打开 http://localhost:8080

### 方式三：从源码重新编译

```powershell
cd data-insight-platform\backend
go build -o ..\dist\data-insight-server.exe .
```

---

## 📡 API 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/api/upload` | 上传文件（`multipart/form-data`，字段名 `file`），支持 CSV/Excel/JSON |
| `GET`  | `/api/records?page=1&pageSize=20&category=` | 分页查询数据，可按分类筛选 |
| `GET`  | `/api/stats` | 全局统计：总数/总和/均值/最大/最小 |
| `GET`  | `/api/category-stats` | 按分类聚合：各类数量与总和（用于饼图/柱状图） |
| `DELETE` | `/api/records/:id` | 删除单条记录 |

### 文件格式要求

CSV / Excel 表头需包含以下列（支持中英文表头）：
- `name` / 名称
- `category` / 类别 / 分类
- `value` / 数值 / 金额 / 销量
- `date` / 日期（可选，缺省用当天）

JSON 支持两种格式：
```json
[{"name":"产品A","category":"电子","value":1200,"date":"2024-01-01"}]
```
或
```json
{"data":[{"name":"产品A","category":"电子","value":1200,"date":"2024-01-01"}]}
```

> 解析器已处理 UTF-8 BOM，带 BOM 的 Windows CSV 也能正常导入。

---

## 🧩 核心功能流程

```
用户上传文件 ──> 后端解析(CSV/Excel/JSON)
                       │
                       ▼
                 SQLite 持久化存储
                       │
        ┌──────────────┼──────────────┐
        ▼              ▼              ▼
   /api/records   /api/stats   /api/category-stats
   (数据表格)     (统计卡片)     (饼图/柱状图)
```

前端通过 `fetch` 调用上述接口，ECharts 渲染图表，Element Plus 提供上传组件与表格。

---

## 💼 面试讲解要点

1. **为什么选 Web 而非小程序/App？**
   该公司业务含「数据处理」，Web 看板最能直观展示后端 + 数据可视化能力，且演示成本低、跨平台。

2. **技术选型理由**
   - Go：并发好、部署简单（单文件），适合后台开发岗位
   - SQLite：零运维，适合 Demo；生产可平滑切换 MySQL/PostgreSQL
   - 纯 Go SQLite 驱动（modernc.org/sqlite）：避免 CGO，Windows 免 GCC 编译

3. **可扩展点（展示架构思维）**
   - 大文件：上传改为异步任务 + 消息队列削峰
   - 性能：热点统计结果用 Redis 缓存
   - 安全：敏感字段脱敏、接口鉴权
   - 多租户：按数据集（dataset）隔离，支持多用户

---

## 🌐 前端依赖（CDN）

运行时需联网加载：
- Vue 3：`https://unpkg.com/vue@3/dist/vue.global.js`
- ECharts 5：`https://cdn.jsdelivr.net/npm/echarts@5/dist/echarts.min.js`
- Element Plus：`https://cdn.jsdelivr.net/npm/element-plus@2/dist/index.full.js`

如需离线部署，将库下载到本地并修改 `index.html` 中的 `<script src>` 路径即可。

---

## 📄 License

MIT · 可自由学习、修改、展示
