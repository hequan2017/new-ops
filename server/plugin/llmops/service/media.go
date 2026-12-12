// Package service llmops：音视频资产（元数据编目 + ASR 转写适配器）与时间范围解析
// 口径：媒体文件仅编目元数据（大小/MIME/类别），转写走 AsrAdapter 可替换点——
// 默认 NoopAsrAdapter 返回未配置错误；转写成功后正文落 rawText 并记 parse 事件。
package service

import (
	"context"
	"encoding/json"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	"github.com/hequan2017/new-ops/server/plugin/llmops/model"
	"github.com/hequan2017/new-ops/server/plugin/plugin-tool/errx"
)

// 错误码（llmops 段续用）
const (
	ErrCodeAsrNotConfigured = 2223
	ErrCodeMediaExtBad      = 2224
	ErrCodeMediaNotTranscribable = 2225
	ErrCodeTimeRange        = 2226
)

// mediaKindExts 扩展名→媒体类别
var mediaKindExts = map[string]string{
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".webp": "image", ".bmp": "image", ".svg": "image",
	".mp3": "audio", ".wav": "audio", ".flac": "audio", ".m4a": "audio", ".aac": "audio", ".ogg": "audio",
	".mp4": "video", ".mov": "video", ".avi": "video", ".mkv": "video", ".webm": "video", ".flv": "video",
}

// MediaKindOf 扩展名→媒体类别（image/audio/video，非媒体返回空串）
func MediaKindOf(ext string) string {
	return mediaKindExts[strings.ToLower(ext)]
}

// AsrAdapter ASR 转写适配器（可替换点：后续接入模型服务或外部转写）
type AsrAdapter interface {
	Transcribe(ctx context.Context, content []byte, filename string) (string, error)
}

// NoopAsrAdapter 默认适配器：未配置转写服务
type NoopAsrAdapter struct{}

func (*NoopAsrAdapter) Transcribe(context.Context, []byte, string) (string, error) {
	return "", codeErr(ErrCodeAsrNotConfigured, "ASR 转写服务未配置")
}

// Asr 当前 ASR 适配器（替换点）
var Asr AsrAdapter = &NoopAsrAdapter{}

// mediaMeta 媒体编目元数据
type mediaMeta struct {
	Filename  string `json:"filename"`
	Ext       string `json:"ext"`
	MIME      string `json:"mime"`
	Kind      string `json:"kind"`
	ParseMode string `json:"parseMode"`
	Note      string `json:"note"`
}

// ImportMedia 音视频/图片上传：仅元数据编目（status=draft，转写/OCR 待适配器）
func (s *LlmopsServiceStruct) ImportMedia(fh *multipart.FileHeader, providedName, tags string) (*model.LlmopsDataAsset, error) {
	if fh == nil || fh.Size == 0 {
		return nil, codeErr(ErrCodeImportNoFile, "上传文件为空")
	}
	if fh.Size > ImportMaxBytes {
		return nil, codeErrf(ErrCodeImportTooBig, "文件超过 %dMB 上限", ImportMaxBytes>>20)
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	kind := MediaKindOf(ext)
	if kind == "" {
		return nil, codeErrf(ErrCodeMediaExtBad, "非媒体文件类型: %s", ext)
	}
	// 不读取内容，仅取元数据（大文件友好）
	meta, _ := json.Marshal(mediaMeta{
		Filename: fh.Filename, Ext: ext, MIME: mimeExts[ext], Kind: kind,
		ParseMode: "metadata-only",
		Note:      "媒体元数据编目，转写/OCR 待适配器扩展",
	})
	asset := &model.LlmopsDataAsset{
		Name:     BuildDocName(providedName, fh.Filename),
		DataType: kind,
		Source:   "upload",
		Status:   "draft",
		MetaJSON: string(meta),
		Tags:     strings.TrimSpace(tags),
		Size:     fh.Size,
	}
	if err := s.repo.CreateDataAsset(s.dbh(), asset); err != nil {
		return nil, codeWrapf(ErrCodeImportFailed, "编目入库失败", err)
	}
	recordAssetEvent(s.dbh(), asset.ID, "collect", "media:"+fh.Filename)
	return asset, nil
}

// TranscribeMedia 音频/视频转写：调 ASR 适配器，成功后正文落 rawText(status=parsed)
func (s *LlmopsServiceStruct) TranscribeMedia(assetId uint) (*model.LlmopsDataAsset, error) {
	asset, err := s.repo.FindDataAssetByID(s.dbh(), assetId)
	if err != nil {
		return nil, codeErr(ErrCodeAssetNotFound, "数据资产不存在")
	}
	if asset.DataType != "audio" && asset.DataType != "video" {
		return nil, codeErrf(ErrCodeMediaNotTranscribable, "仅音频/视频资产支持转写（当前 %s）", asset.DataType)
	}
	text, err := Asr.Transcribe(context.Background(), nil, asset.Name)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateDataAssetColumns(s.dbh(), asset, map[string]any{
		"raw_text": text, "status": "parsed",
	}); err != nil {
		return nil, errx.Wrap(ErrCodeLlmopsStore, "更新转写结果失败", err)
	}
	recordAssetEvent(s.dbh(), assetId, "parse", "ASR 转写完成")
	asset.RawText = text
	asset.Status = "parsed"
	return asset, nil
}

// ParseTimeRange 时间范围解析（支持 RFC3339 / 2006-01-02 15:04:05 / 2006-01-02，begin>end 报错）
func ParseTimeRange(begin, end string) (time.Time, time.Time, error) {
	var zero time.Time
	if begin == "" && end == "" {
		return zero, zero, nil
	}
	parse := func(s, field string) (time.Time, error) {
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
			if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
				return t, nil
			}
		}
		return zero, codeErrf(ErrCodeTimeRange, "%s 时间格式非法: %s", field, s)
	}
	bt, et := zero, zero
	var err error
	if begin != "" {
		if bt, err = parse(begin, "begin"); err != nil {
			return zero, zero, err
		}
	}
	if end != "" {
		if et, err = parse(end, "end"); err != nil {
			return zero, zero, err
		}
	}
	if !bt.IsZero() && !et.IsZero() && bt.After(et) {
		return zero, zero, codeErr(ErrCodeTimeRange, "begin 不得晚于 end")
	}
	return bt, et, nil
}
