package main

type Category struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	ParentID int64  `json:"parentId"`
	Sort     int64  `json:"sort"`
	Count    int    `json:"count"`
}

type CategoryRef struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type ManagedDir struct {
	ID         int64  `json:"id"`
	Path       string `json:"path"`
	Name       string `json:"name"`
	Kind       string `json:"kind"` // created=应用内新建；linked=接管本地已有目录
	Count      int    `json:"count"`
	// TotalSize 这个文件夹里（含子文件夹）已建档文件的总大小，字节
	TotalSize  int64 `json:"totalSize"`
	LastScanAt int64 `json:"lastScanAt"`
	Scanning   bool   `json:"scanning"`
	Missing    bool   `json:"missing"`
	// 重复文件：DupGroups=重复的组数，DupFiles=多余的份数（每组只留一份时需要删掉的个数）
	DupGroups int `json:"dupGroups"`
	DupFiles  int `json:"dupFiles"`
}

type FileItem struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Ext         string `json:"ext"`
	Kind        string `json:"kind"`
	Size        int64  `json:"size"`
	Mtime       int64  `json:"mtime"`
	CreatedAt   int64  `json:"createdAt"`
	AbsPath     string `json:"absPath"`
	RelPath     string `json:"relPath"`
	Source      string `json:"source"`
	DirID       int64  `json:"dirId"`
	DirName     string `json:"dirName"`
	ThumbStatus string `json:"thumbStatus"`
	Missing     bool   `json:"missing"`
	MD5         string `json:"md5"`
	// 列表里标记「这个文件在这一层文件夹里还有内容一模一样的副本」
	Dup        bool          `json:"dup"`
	DupCount   int           `json:"dupCount"`
	Categories []CategoryRef `json:"categories"`
}

// DupGroup 一组内容完全相同的文件（同一个托管文件夹里）。
type DupGroup struct {
	MD5   string     `json:"md5"`
	Size  int64      `json:"size"`
	Kind  string     `json:"kind"`
	Files []FileItem `json:"files"`
}

// DupResult 某个文件夹的重复文件清单。
type DupResult struct {
	DirID       int64      `json:"dirId"`
	DirName     string     `json:"dirName"`
	DirPath     string     `json:"dirPath"`
	Groups      []DupGroup `json:"groups"`
	TotalFiles  int        `json:"totalFiles"`  // 参与重复的文件总数
	Redundant   int        `json:"redundant"`   // 多余份数（每组留一份）
	WastedBytes int64      `json:"wastedBytes"` // 删掉多余份数可释放的空间
}

type ListQuery struct {
	Scope          string `json:"scope"`
	CategoryID     int64  `json:"categoryId"`
	DirID          int64  `json:"dirId"`
	// SubPath：在文件夹里往下钻到哪一层（相对根目录，空字符串=根目录）
	SubPath        string `json:"subPath"`
	Kind           string `json:"kind"`
	Keyword        string `json:"keyword"`
	Sort           string `json:"sort"`
	Page           int    `json:"page"`
	PageSize       int    `json:"pageSize"`
	IncludeMissing bool   `json:"includeMissing"`
}

// SubDir 文件夹里的一个子文件夹（用于一层一层往下浏览）。
type SubDir struct {
	Name      string `json:"name"`
	Rel       string `json:"rel"`       // 相对根目录，如 "a/b"
	Count     int    `json:"count"`     // 这个子文件夹里（含更深的层）已建档的文件数
	TotalSize int64  `json:"totalSize"` // 这个子文件夹里（含更深的层）已建档文件的总字节数
}

type ListResult struct {
	Items    []FileItem `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
}

type Stats struct {
	Total      int   `json:"total"`
	Images     int   `json:"images"`
	Videos     int   `json:"videos"`
	Audios     int   `json:"audios"`
	Docs       int   `json:"docs"`
	Others     int   `json:"others"`
	Uploads    int   `json:"uploads"`
	Pending    int   `json:"pending"`
	Thumbed    int   `json:"thumbed"`
	ThumbBytes int64 `json:"thumbBytes"`
	TotalSize  int64 `json:"totalSize"`
}

type Settings struct {
	ExeDir     string `json:"exeDir"`
	DataDir    string `json:"dataDir"`
	FFmpeg     string `json:"ffmpeg"`
	Mpv        string `json:"mpv"`
	Version    string `json:"version"`
	PageSize   int    `json:"pageSize"`
	DataDirMsg string `json:"dataDirMsg"`
}

type UploadSession struct {
	Running    bool   `json:"running"`
	URL        string `json:"url"`
	QR         string `json:"qr"`
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	DirID      int64  `json:"dirId"`
	Target     string `json:"target"`
	TargetPath string `json:"targetPath"`
	Received   int64  `json:"received"`
	LastFile   string `json:"lastFile"`
	Error      string `json:"error"`
	Hint       string `json:"hint"`
	StartedAt  int64  `json:"startedAt"`
}

type Bootstrap struct {
	Categories []Category    `json:"categories"`
	Dirs       []ManagedDir  `json:"dirs"`
	Stats      Stats         `json:"stats"`
	Settings   Settings      `json:"settings"`
	Upload     UploadSession `json:"upload"`
}

// AboutInfo 「关于」面板要显示的信息。
type AboutInfo struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	BuildTime string `json:"buildTime"`
	Author    string `json:"author"`
	Wechat    string `json:"wechat"` // 微信公众号宣传图（内嵌静态资源）
}
