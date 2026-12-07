// Package seed loads repeatable demo content used by the public site and tests.
package seed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yisskqu/TwilightLog/services/api/internal/content"
	"github.com/yisskqu/TwilightLog/services/api/internal/media"
	"github.com/yisskqu/TwilightLog/services/api/internal/platform/storage"
)

// Stats reports how many demo rows are present after the run.
type Stats struct {
	Media          int
	ArticleColumns int
	Articles       int
	PhotoColumns   int
	Albums         int
	Photos         int
}

// Options controls optional bulk data generation on top of the base dataset.
type Options struct {
	// BulkAlbumsPerColumn adds repeatable test albums to every photo column.
	BulkAlbumsPerColumn int
	// ForceMedia reprocesses bundled seed photographs even when derivatives exist.
	ForceMedia bool
}

type seeder struct {
	pool      *pgxpool.Pool
	backend   storage.Backend
	processor media.Processor
	ownerID   string
	opts      Options
	stats     Stats
}

// Run upserts the demo dataset. It is safe to execute repeatedly.
func Run(ctx context.Context, pool *pgxpool.Pool, backend storage.Backend, ownerID string, logger *slog.Logger, opts Options) (Stats, error) {
	if logger == nil {
		logger = slog.Default()
	}
	s := &seeder{
		pool:      pool,
		backend:   backend,
		processor: media.NewLocalProcessor(backend, logger),
		ownerID:   ownerID,
		opts:      opts,
	}
	if err := s.run(ctx); err != nil {
		return Stats{}, err
	}
	return s.stats, nil
}

func (s *seeder) run(ctx context.Context) error {
	articleColumns := []struct {
		id, slug, name, description string
		tags                        []string
	}{
		{seedUUID(1, 1), "tech", "技术笔记", "工程实践、语言与工具的使用记录。", []string{"技术", "前端"}},
		{seedUUID(1, 2), "travel", "旅记", "路途中的观察、路线与见闻。", []string{"旅记", "摄影"}},
		{seedUUID(1, 3), "notes", "随笔", "日常片段与慢下来的练习。", []string{"生活"}},
	}
	for i, column := range articleColumns {
		mediaID := seedUUID(6, i+1)
		if err := s.ensureMedia(ctx, mediaID, media.PurposeArticle, i, 1200, 800); err != nil {
			return err
		}
		if err := s.upsertColumn(ctx, content.EntityArticleColumn, column.id, column.slug,
			map[string]any{"name": column.name, "description": column.description, "coverMediaId": mediaID},
			column.tags, i); err != nil {
			return err
		}
		s.stats.ArticleColumns++
	}

	articleSpecs := articleSeedSpecs()
	for i, spec := range articleSpecs {
		mediaID := ""
		if spec.cover {
			mediaID = seedUUID(6, 10+i)
			if err := s.ensureMedia(ctx, mediaID, media.PurposeArticle, 20+i, 1200, 800); err != nil {
				return err
			}
		}
		if err := s.upsertArticle(ctx, spec, mediaID, i); err != nil {
			return err
		}
		s.stats.Articles++
	}

	photoColumns := []struct {
		id, slug, name, description, theme string
		tags                               []string
	}{
		{seedUUID(3, 1), "street", "街头", "城市里的人、光与偶然。", "街拍", []string{"街拍", "人文"}},
		{seedUUID(3, 2), "landscape", "风景", "自然光线下的地貌与季节。", "自然风光", []string{"自然风光"}},
		{seedUUID(3, 3), "cityscape", "城市风光", "从高处和街角看城市轮廓。", "城市风光", []string{"城市", "夜景"}},
	}
	for i, column := range photoColumns {
		mediaID := seedUUID(7, i+1)
		if err := s.ensureMedia(ctx, mediaID, media.PurposePhoto, 40+i, 1200, 800); err != nil {
			return err
		}
		if err := s.upsertColumn(ctx, content.EntityPhotoColumn, column.id, column.slug,
			map[string]any{
				"name": column.name, "description": column.description,
				"theme": column.theme, "coverMediaId": mediaID,
			}, column.tags, i); err != nil {
			return err
		}
		s.stats.PhotoColumns++
	}

	albums := append(albumSeedSpecs(), bulkAlbumSpecs(s.opts.BulkAlbumsPerColumn)...)
	for i, album := range albums {
		mediaID := ""
		if album.hasPhotos {
			mediaID = seedUUID(4, 100+i)
			if err := s.ensureMedia(ctx, mediaID, media.PurposePhoto, 60+i, 1200, 800); err != nil {
				return err
			}
		}
		if err := s.upsertAlbum(ctx, album, mediaID, i); err != nil {
			return err
		}
		s.stats.Albums++
	}

	photoIndex := 0
	for _, album := range albums {
		if !album.hasPhotos {
			continue
		}
		for j := 0; j < album.photoCount; j++ {
			photoIndex++
			// Bulk rows use a high offset so they never collide with the draft
			// photo (n=90) or the fixed demo dataset.
			seq := photoIndex
			if album.bulk {
				seq += 10000
			}
			photoID := seedUUID(5, seq)
			mediaID := seedUUID(8, seq)
			width, height := 1200, 800
			if photoIndex%3 == 0 {
				width, height = 900, 1200
			}
			if err := s.ensureMedia(ctx, mediaID, media.PurposePhoto, 100+photoIndex, width, height); err != nil {
				return err
			}
			createdAt := time.Now().Add(-time.Duration(photoIndex*3) * 24 * time.Hour)
			title := fmt.Sprintf("%s %02d", album.photoTitle, j+1)
			description := fmt.Sprintf("%s，%s。", album.photoDescription, album.photoTitle)
			tags := album.photoTags
			if err := s.upsertPhoto(ctx, photoID, album.id, mediaID, title, description,
				album.photoLocation, createdAt, tags, "published", photoIndex); err != nil {
				return err
			}
			s.stats.Photos++
		}
	}

	// One draft photo proves non-public rows never reach the read API.
	draftPhotoID := seedUUID(5, 90)
	draftMediaID := seedUUID(8, 90)
	if err := s.ensureMedia(ctx, draftMediaID, media.PurposePhoto, 190, 1200, 800); err != nil {
		return err
	}
	if err := s.upsertPhoto(ctx, draftPhotoID, albums[0].id, draftMediaID, "未提交的草稿",
		"这张照片仍处于草稿状态。", "", time.Now(), []string{"街拍"}, "draft", 90); err != nil {
		return err
	}

	if err := s.upsertRecommendations(ctx, []string{
		content.EntityArticle + ":" + seedUUID(2, 1),
		content.EntityAlbum + ":" + seedUUID(4, 1),
		content.EntityArticle + ":" + seedUUID(2, 3),
		content.EntityAlbum + ":" + seedUUID(4, 2),
		content.EntityArticle + ":" + seedUUID(2, 5),
	}); err != nil {
		return err
	}

	if err := s.upsertHomeAlbums(ctx, []string{
		seedUUID(4, 1), seedUUID(4, 2), seedUUID(4, 3),
	}); err != nil {
		return err
	}

	return s.countMedia(ctx)
}

func (s *seeder) countMedia(ctx context.Context) error {
	return s.pool.QueryRow(ctx,
		`SELECT count(*) FROM media_assets WHERE storage_key LIKE 'private/seed/%'`).Scan(&s.stats.Media)
}

type articleSpec struct {
	id, slug, columnSlug, title, summary, body string
	tags                                       []string
	cover                                      bool
	daysAgo                                    int
	status                                     string // published, draft, offline, trashed
	pending                                    *articleSpec
}

func articleSeedSpecs() []articleSpec {
	return []articleSpec{
		{
			id: seedUUID(2, 1), slug: "night-city-rain", columnSlug: "notes",
			title: "夜行城市：雨夜街拍的曝光取舍", summary: "在雨夜拍摄城市街景，霓虹与积水如何兼顾。",
			body: "# 雨夜的光\n\n雨把霓虹揉进积水里，快门时间成了取舍。\n\n## 参数\n\n- 光圈 f/2.8\n- 快门 1/60s\n- ISO 3200\n\n先保住高光，再给暗部留一点呼吸。",
			tags: []string{"摄影", "生活", "城市"}, cover: true, daysAgo: 1, status: "published",
		},
		{
			id: seedUUID(2, 2), slug: "go-observability", columnSlug: "tech",
			title: "Go 服务的可观测性入门", summary: "从日志、指标到追踪，给一个小服务补上基本观测能力。",
			body: "# 可观测性\n\n观测不是日志越多越好，而是出问题时能快速回答三个问题。\n\n```go\nfunc main() {\n    slog.Info(\"server started\")\n}\n```\n\n代码之外，更重要的是统一字段与请求 ID。",
			tags: []string{"技术"}, cover: true, daysAgo: 3, status: "published",
			pending: &articleSpec{
				title: "Go 服务的可观测性入门（修订）", summary: "补充指标与追踪章节，等待审核。",
				body: "# 修订中的版本\n\n这一版仍在审核中，公开端应继续显示旧版本。",
				tags: []string{"技术", "前端"},
			},
		},
		{
			id: seedUUID(2, 3), slug: "kyoto-four-days", columnSlug: "travel",
			title: "京都四日：从清水寺到鸭川", summary: "避开人流的四条散步路线，以及每天的落脚点。",
			body: "# 第一日\n\n清晨的清水寺还没有旅行团，石阶上只有扫地的声音。\n\n# 第四日\n\n鸭川边的风把四天的疲惫吹散。",
			tags: []string{"旅记", "摄影"}, cover: true, daysAgo: 6, status: "published",
		},
		{
			id: seedUUID(2, 4), slug: "astro-static-blog", columnSlug: "tech",
			title: "用 Astro 构建静态博客", summary: "静态生成的取舍、目录结构与图片处理方式。",
			body: "# 为什么是静态\n\n内容站的请求大多是读取，静态文件最直接。\n\n```js\nconst posts = await Astro.glob('./posts/*.md');\n```\n\n## 构建的代价\n\n假设有 $n$ 个页面，每个页面平均耗时 $t_i$，总构建时间近似为：\n\n$$\nT = \\sum_{i=1}^{n} t_i\n$$\n\n发布链路可以简化为：\n\n```mermaid\nflowchart LR\n  A[编辑提交] --> B[管理员审批]\n  B --> C[Astro 构建]\n  C --> D[静态发布]\n```\n\n构建失败时旧版本继续服务，是静态站的额外好处。",
			tags: []string{"前端", "技术"}, cover: true, daysAgo: 9, status: "published",
		},
		{
			id: seedUUID(2, 5), slug: "tide-and-rocks", columnSlug: "travel",
			title: "潮汐与礁石：海边长曝光的节奏", summary: "等一场退潮，把海面拍成雾。",
			body: "# 等潮\n\n潮位表比天气更可靠。\n\n长曝光把浪抹平，但礁石的纹理需要保留，所以曝光不能一味拉长。",
			tags: []string{"摄影", "旅记"}, cover: true, daysAgo: 12, status: "published",
		},
		{
			id: seedUUID(2, 6), slug: "postgres-index-notes", columnSlug: "tech",
			title: "PostgreSQL 索引选择笔记", summary: "B-tree、GIN 与 trigram 各自适合什么问题。",
			body: "# 索引不是越多越好\n\n先看查询模式，再决定索引。\n\n```sql\nCREATE INDEX ON articles USING gin ((payload ->> 'title') gin_trgm_ops);\n```\n\n模糊搜索与精确匹配要分开考虑。",
			tags: []string{"技术"}, cover: true, daysAgo: 15, status: "published",
		},
		{
			id: seedUUID(2, 7), slug: "mountain-mist", columnSlug: "travel",
			title: "山间晨雾", summary: "五点出发，只为一段十分钟的雾。",
			body: "# 早起\n\n雾散得比想象中快，手忙脚乱地换镜头也是旅途的一部分。",
			tags: []string{"旅记"}, cover: true, daysAgo: 18, status: "published",
		},
		{
			id: seedUUID(2, 8), slug: "dark-theme-tokens", columnSlug: "tech",
			title: "设计 token 与暗色主题", summary: "用语义化 token 管理两套主题，而不是到处写颜色值。",
			body: "# 语义化\n\n颜色要有名字，并且名字描述用途，而不是色相。",
			tags: []string{"前端"}, cover: true, daysAgo: 21, status: "published",
		},
		{
			id: seedUUID(2, 9), slug: "convenience-store-4am", columnSlug: "notes",
			title: "凌晨四点的便利店", summary: "城市安静下来之后，灯还亮着的地方。",
			body: "# 四点\n\n收银员在补货，热柜的声音比白天清楚。",
			tags: []string{"生活"}, cover: false, daysAgo: 24, status: "published",
		},
		{
			id: seedUUID(2, 10), slug: "practice-of-slowing-down", columnSlug: "notes",
			title: "关于慢下来的练习", summary: "把注意力放回手头的一件事。",
			body: "# 慢\n\n慢不是拖延，而是让动作完整。",
			tags: []string{"生活"}, cover: false, daysAgo: 27, status: "published",
		},
		{
			id: seedUUID(2, 11), slug: "unfinished-draft", columnSlug: "notes",
			title: "尚未完成的草稿", summary: "草稿不应出现在公开接口。",
			body: "草稿正文。", tags: []string{"生活"}, daysAgo: 2, status: "draft",
		},
		{
			id: seedUUID(2, 12), slug: "offline-article", columnSlug: "tech",
			title: "已下线的旧文章", summary: "下线后公开端不可见。",
			body: "下线正文。", tags: []string{"技术"}, daysAgo: 30, status: "offline",
		},
		{
			id: seedUUID(2, 13), slug: "trashed-article", columnSlug: "tech",
			title: "回收站里的文章", summary: "回收站内容不可见。",
			body: "回收站正文。", tags: []string{"技术"}, daysAgo: 33, status: "trashed",
		},
		{
			id: seedUUID(2, 14), slug: "kyoto-rain-seven-days", columnSlug: "travel",
			title: "京都的雨，落了七天",
			summary: "连续七天的雨，把京都走成了一条缓慢的线。",
			body: `# 京都的雨，落了七天

出发前查过天气，预报说一连七天有雨。我把它当成一件好事：雨天的京都，人少，光软，石板路会把招牌和灯笼揉成一片模糊的倒影。

## 抵达

飞机落地时已经入夜。从关西机场到京都站，haruka 的窗外一片漆黑，偶尔闪过的便利店像海面上的浮标。我把行李寄存在车站，先去吃了一碗乌冬。汤很清，葱花浮在表面，热气在玻璃上结了一层雾。

> 旅行真正开始的时刻，往往不是落地，而是你第一次在陌生的街上不知道该往哪走。

## 第一天：鸭川

第二天清早，雨下得很细。鸭川的河滩上有人在跑步，有人撑着伞坐着发呆。水位比想象中高，河水是浅灰色，几只白鹭站在浅滩上，一动不动。

我沿着河岸往北走，经过四条大桥、三条大桥，一直走到出町柳。沿途的樱花树只剩枝干，雨落在上面，顺着树皮往下淌。

- 从七条走到出町柳，大约两小时
- 中途可以在三条附近买一杯咖啡
- 傍晚回到四条，桥上的风会明显变大

## 雨里的寺院

雨天的南禅寺几乎没有游客。三门下的木地板被雨水打湿，颜色很深，走近能闻到木头和陈年香火混在一起的味道。

![雨后的寺院庭园](/images/article-temple.jpg)

我在方丈庭园坐了很久。枯山水被雨淋成深色，石头之间的苔藓反而更绿。旁边一位老人一直在画速写，铅笔在纸上沙沙作响，那是整个院子里唯一持续的声音。

### 水路阁

从南禅寺往北，是明治年间修的水路阁。红砖拱门架在山谷里，雨水从砖缝里渗出来，长出一层暗绿色的青苔。

站在拱门下往上看，能看到一线天。那天恰好有一队小学生经过，雨衣是明黄色的，在灰色的背景里非常醒目。

## 一间旧书店

第三天下午，在寺町通的一家旧书店里躲雨。店主是个很瘦的老人，正在用胶带修补一本昭和年间的摄影集。我翻到一本 1970 年代的京都写真，黑白的，街上的汽车还是方头方脑的样子。

> 书店里没有音乐，只有雨声和翻页声。

我买了一本薄薄的随笔集，封面已经泛黄。结账时老人问我从哪里来，我说中国。他点点头，说京都不大，慢慢走就好。

## 离开之前

第七天早上，雨终于停了。鸭川的水位退下去一些，河滩上有人开始铺野餐垫。我在桥上站了一会儿，把相机收进包里，没有拍最后一张照片。

有些地方，你离开时才知道自己已经熟悉了它的声音：雨落在伞面上的声音，寺院木地板被踩响的声音，还有夜里便利店的自动门。

---

回程的 haruka 上，我又路过了那片漆黑。这次能看清一些东西了——远处零星的灯火，近处一闪而过的站台。七天里走过的路，在黑暗里连成一条线。`,
			tags: []string{"旅记", "摄影", "京都"}, cover: true, daysAgo: 0, status: "published",
		},
		{
			id: seedUUID(2, 15), slug: "night-walk-notes", columnSlug: "notes",
			title: "夜行笔记：把城市当作一间暗房",
			summary: "十一点以后出门，不带目的地走两小时。",
			body: `# 夜行笔记：把城市当作一间暗房

有一段时间，我习惯在晚上十一点以后出门，不带目的地走两小时。城市在这个时间会换一副面孔：白天被效率占据的街道，晚上变成了一个巨大的暗房，灯光在显影液里慢慢浮出来。

## 光

夜里的光是有层次的。便利店的白光是硬的，路灯的钠光是软的，商店打烊后残留的灯箱，像没关掉的电视。

我更喜欢那些"不够亮"的地方：居民楼里一扇还亮着的窗，修车铺门口的一盏工作灯，天桥下面被货车挡住一半的招牌。

> 白天拍照是在记录，夜里拍照更像是在打捞。

- 把 ISO 提高，接受噪点
- 找有反光的地面，雨后的柏油路是天然的镜子
- 不要急着举起相机，先站一会儿，等眼睛适应

![河边入夜的城市](/images/hero-dusk.jpg)

## 声音

夜里能听见白天听不见的声音：卷帘门拉下来的哗啦声，外卖电动车经过的电机声，还有远处某个窗口传出来的电视剧对白。

有一次在桥上，我听见下面有人在练习萨克斯。曲子不完整，总是吹到同一个地方就停下来。我在桥上听了二十分钟，直到他收起乐器，骑车走了。

## 人

夜里的行人很少，因此每个出现的人都显得有故事。

- 蹲在路边吃关东煮的年轻人
- 把自行车锁在树下、自己坐在长椅上看手机的中年人
- 在自动贩卖机前犹豫很久，最后什么也没买的女孩

我不拍他们的脸。背影和侧影已经够了，夜色会补上剩下的部分。

## 回程

凌晨一点，街道开始有清洁车经过。便利店的灯依旧亮着，店员在补货，热柜发出低低的嗡鸣。

走回家的最后一段路，路灯一盏一盏地往后退。我通常在这个时候把相机收起来，因为最好的画面往往不属于照片，而属于走完这段路之后，身体里留下的那点安静。`,
			tags: []string{"生活", "夜行", "城市"}, cover: true, daysAgo: 2, status: "published",
		},
		{
			id: seedUUID(2, 16), slug: "long-lived-static-site", columnSlug: "tech",
			title: "长期维护一个静态站点：从构建到观测",
			summary: "静态站点只解决了渲染，维护才是长期成本。",
			body: `# 长期维护一个静态站点：从构建到观测

静态站点最容易被误解的一点是：它只解决了"渲染"，没有解决"维护"。当内容开始增长、图片越来越多、部署频率变高时，真正花时间的往往是构建之外的环节。

## 目录与构建

我倾向于把站点拆成三层：内容、构建、边缘。内容层只负责产生数据，构建层把数据变成静态文件，边缘层只做缓存和分发。

~~~bash
pnpm install
pnpm build
~~~

构建脚本应该保持幂等。同一个 commit，在任何一台机器上应该产出几乎一致的产物，否则缓存与回滚都会变得不可靠。

### 构建时间

当页面数量超过几百个之后，构建时间会从"可以忽略"变成"需要管理"：

- 图片处理和压缩是最大的变量
- 远程 API 请求必须设置超时与重试
- 增量构建只适合部分场景，不要过早引入

## 图片管线

图片是静态站点里最容易被低估的部分。

~~~go
// 只生成真正会被使用的尺寸
widths := []int{480, 960, 1440}
for _, w := range widths {
    if err := resize(src, w); err != nil {
        return err
    }
}
~~~

经验是：先确定容器比例，再决定裁切方式。用横图填充竖版容器，无论 object-fit 怎么写，视觉上都会像被压扁。

## 缓存与部署

静态资源适合长缓存，HTML 适合短缓存。文件名带 hash 的资源可以设置一年，index.html 最好不超过几分钟。

> 缓存不是性能优化，而是正确性问题。缓存策略错了，用户看到的可能是昨天的页面。

部署时我会遵守两个原则：

1. 先上传资源，再切换 HTML
2. 保留至少两个历史版本，回滚只改一个软链接

## 观测

静态站点也需要观测，只是观测的对象不同：

- 构建时长与失败率
- 首屏指标（LCP、CLS）
- 404 与 5xx 的比例
- 证书到期时间

~~~sql
SELECT date_trunc('day', created_at) AS day, count(*)
FROM page_views
WHERE status >= 400
GROUP BY 1
ORDER BY 1 DESC;
~~~

这些指标不需要复杂的平台，一张每天更新的仪表盘就够了。关键是有人看，并且知道异常时该做什么。

## 结语

静态不是"少做事"，而是把复杂度挪到了构建和部署阶段。把这两段打磨好，站点才能安静地运行很久。`,
			tags: []string{"技术", "前端", "运维"}, cover: true, daysAgo: 4, status: "published",
		},
	}
}

type albumSpec struct {
	id, slug, columnSlug, title, description, location, shotAt string
	tags                                                       []string
	daysAgo                                                    int
	hasPhotos                                                  bool
	bulk                                                       bool
	photoCount                                                 int
	photoTitle, photoDescription, photoLocation                string
	photoTags                                                  []string
}

func albumSeedSpecs() []albumSpec {
	return []albumSpec{
		{
			id: seedUUID(4, 1), slug: "neon-rain", columnSlug: "street",
			title: "雨夜霓虹", description: "雨停之前的两个小时。", location: "上海 · 南京东路",
			shotAt: "2026-10-18", tags: []string{"街拍", "夜景", "城市"}, daysAgo: 10,
			hasPhotos: true, photoCount: 5, photoTitle: "霓虹倒影", photoDescription: "积水里的灯牌",
			photoLocation: "上海 · 南京东路", photoTags: []string{"街拍", "夜景"},
		},
		{
			id: seedUUID(4, 2), slug: "afternoon-alley", columnSlug: "street",
			title: "巷口的午后", description: "旧城区里缓慢的时间。", location: "苏州 · 平江路",
			shotAt: "2026-09-27", tags: []string{"街拍", "人文"}, daysAgo: 20,
			hasPhotos: true, photoCount: 5, photoTitle: "巷口", photoDescription: "午后的光落在墙上",
			photoLocation: "苏州 · 平江路", photoTags: []string{"街拍", "人文"},
		},
		{
			id: seedUUID(4, 3), slug: "intertidal-zone", columnSlug: "landscape",
			title: "潮间带", description: "退潮之后露出的礁石。", location: "舟山 · 东极岛",
			shotAt: "2026-08-15", tags: []string{"自然风光"}, daysAgo: 30,
			hasPhotos: true, photoCount: 5, photoTitle: "潮间带", photoDescription: "潮汐退去后的礁石",
			photoLocation: "舟山 · 东极岛", photoTags: []string{"自然风光"},
		},
		{
			id: seedUUID(4, 4), slug: "ridge-line", columnSlug: "landscape",
			title: "山脊线", description: "晨雾里的山脊与草坡。", location: "云南 · 雨崩",
			shotAt: "2026-07-04", tags: []string{"自然风光"}, daysAgo: 40,
			hasPhotos: true, photoCount: 5, photoTitle: "山脊", photoDescription: "雾散之前的山脊线",
			photoLocation: "云南 · 雨崩", photoTags: []string{"自然风光"},
		},
		{
			id: seedUUID(4, 5), slug: "skyline", columnSlug: "cityscape",
			title: "天际线", description: "从高处看城市的边缘。", location: "深圳 · 莲花山",
			shotAt: "2026-06-11", tags: []string{"城市", "夜景"}, daysAgo: 50,
			hasPhotos: true, photoCount: 5, photoTitle: "天际线", photoDescription: "入夜前的城市轮廓",
			photoLocation: "深圳 · 莲花山", photoTags: []string{"城市", "夜景"},
		},
		{
			id: seedUUID(4, 6), slug: "old-town-walk", columnSlug: "cityscape",
			title: "旧城散步", description: "沿着旧城墙走一圈。", location: "西安 · 城墙",
			shotAt: "2026-05-06", tags: []string{"城市", "人文"}, daysAgo: 60,
			hasPhotos: true, photoCount: 5, photoTitle: "旧城", photoDescription: "城墙边的日常",
			photoLocation: "西安 · 城墙", photoTags: []string{"城市", "人文"},
		},
		{
			id: seedUUID(4, 7), slug: "empty-album", columnSlug: "cityscape",
			title: "空相册", description: "还没有公开照片的相册，不应出现在公开列表。",
			location: "", shotAt: "", tags: []string{"城市"}, daysAgo: 5,
			hasPhotos: false,
		},
	}
}

// bulkAlbumSpecs builds extra repeatable albums so long-list layouts and
// pagination can be exercised with realistic volume.
func bulkAlbumSpecs(perColumn int) []albumSpec {
	if perColumn <= 0 {
		return nil
	}
	columns := []struct {
		slug, name string
		tags       []string
	}{
		{"street", "街头", []string{"街拍", "人文"}},
		{"landscape", "风景", []string{"自然风光"}},
		{"cityscape", "城市风光", []string{"城市", "夜景"}},
	}
	locations := []string{
		"上海 · 外滩", "杭州 · 北山街", "成都 · 玉林路",
		"厦门 · 沙坡尾", "青岛 · 八大关", "重庆 · 山城巷",
	}
	specs := make([]albumSpec, 0, perColumn*len(columns))
	for ci, column := range columns {
		for k := 1; k <= perColumn; k++ {
			seq := ci*100 + k
			location := locations[(ci+k)%len(locations)]
			shotAt := time.Date(2025, time.Month(1+(ci+k)%12), 1+((ci+k)*3)%27, 0, 0, 0, 0, time.UTC)
			tags := append(append([]string{}, column.tags...), "测试")
			specs = append(specs, albumSpec{
				id:               seedUUID(4, 1000+seq),
				slug:             fmt.Sprintf("%s-test-%02d", column.slug, k),
				columnSlug:       column.slug,
				title:            fmt.Sprintf("%s练习 %02d", column.name, k),
				description:      fmt.Sprintf("用于列表与分页测试的%s相册。", column.name),
				location:         location,
				shotAt:           shotAt.Format("2006-01-02"),
				tags:             tags,
				daysAgo:          70 + seq,
				hasPhotos:        true,
				bulk:             true,
				photoCount:       4,
				photoTitle:       "测试照片",
				photoDescription: "批量生成的测试照片",
				photoLocation:    location,
				photoTags:        column.tags,
			})
		}
	}
	return specs
}

func (s *seeder) upsertColumn(ctx context.Context, entityType, id, slug string, payload map[string]any, tags []string, offset int) error {
	table := "article_columns"
	scope := content.ScopeArticle
	if entityType == content.EntityPhotoColumn {
		table = "photo_columns"
		scope = content.ScopePhoto
	}
	createdAt := time.Now().Add(-time.Duration(offset+30) * 24 * time.Hour)
	_, err := s.pool.Exec(ctx, fmt.Sprintf(`
		INSERT INTO %s (id, slug, status, created_by, created_at, updated_at)
		VALUES ($1, $2, 'published', $3, $4, now())
		ON CONFLICT (id) DO UPDATE SET slug = EXCLUDED.slug, status = 'published',
		    deleted_at = NULL, updated_at = now()
	`, table), id, slug, s.ownerID, createdAt)
	if err != nil {
		return fmt.Errorf("upsert %s: %w", table, err)
	}

	publishedAt := createdAt
	versionID, err := s.upsertVersion(ctx, entityType, id, 1, "approved", payload, &publishedAt)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, fmt.Sprintf(
		`UPDATE %s SET published_version_id = $2 WHERE id = $1`, table), id, versionID); err != nil {
		return fmt.Errorf("link %s version: %w", table, err)
	}
	return s.replaceTags(ctx, versionID, scope, tags)
}

func (s *seeder) upsertArticle(ctx context.Context, spec articleSpec, mediaID string, offset int) error {
	columnID := seedUUID(1, columnIndex(spec.columnSlug))
	publishedAt := time.Now().Add(-time.Duration(spec.daysAgo) * 24 * time.Hour)
	status := spec.status
	var deletedAt *time.Time
	if status == "trashed" {
		now := time.Now()
		deletedAt = &now
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO articles (id, column_id, slug, status, deleted_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (id) DO UPDATE SET column_id = EXCLUDED.column_id, slug = EXCLUDED.slug,
		    status = EXCLUDED.status, deleted_at = EXCLUDED.deleted_at, updated_at = now()
	`, spec.id, columnID, spec.slug, status, deletedAt, s.ownerID, publishedAt)
	if err != nil {
		return fmt.Errorf("upsert article: %w", err)
	}

	payload := map[string]any{
		"title": spec.title, "summary": spec.summary,
		"bodyMarkdown": spec.body, "bodyIndex": bodyIndex(spec.body),
		"coverMediaId": mediaID,
	}
	versionStatus := "approved"
	if status == "draft" {
		versionStatus = "draft"
	}
	versionID, err := s.upsertVersion(ctx, content.EntityArticle, spec.id, 1, versionStatus, payload, &publishedAt)
	if err != nil {
		return err
	}
	if err := s.replaceTags(ctx, versionID, content.ScopeArticle, spec.tags); err != nil {
		return err
	}

	var publishedVersionID any
	if status == "published" || status == "offline" {
		publishedVersionID = versionID
	}
	if _, err := s.pool.Exec(ctx, `UPDATE articles SET published_version_id = $2 WHERE id = $1`,
		spec.id, publishedVersionID); err != nil {
		return fmt.Errorf("link article version: %w", err)
	}

	if spec.pending != nil {
		pendingPayload := map[string]any{
			"title": spec.pending.title, "summary": spec.pending.summary,
			"bodyMarkdown": spec.pending.body, "bodyIndex": bodyIndex(spec.pending.body),
			"coverMediaId": mediaID,
		}
		pendingVersion, err := s.upsertVersion(ctx, content.EntityArticle, spec.id, 2, "pending", pendingPayload, nil)
		if err != nil {
			return err
		}
		if err := s.replaceTags(ctx, pendingVersion, content.ScopeArticle, spec.pending.tags); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) upsertAlbum(ctx context.Context, spec albumSpec, mediaID string, offset int) error {
	columnID := seedUUID(3, photoColumnIndex(spec.columnSlug))
	publishedAt := time.Now().Add(-time.Duration(spec.daysAgo) * 24 * time.Hour)
	_, err := s.pool.Exec(ctx, `
		INSERT INTO albums (id, column_id, slug, status, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, 'published', $4, $5, now())
		ON CONFLICT (id) DO UPDATE SET column_id = EXCLUDED.column_id, slug = EXCLUDED.slug,
		    status = 'published', deleted_at = NULL, updated_at = now()
	`, spec.id, columnID, spec.slug, s.ownerID, publishedAt)
	if err != nil {
		return fmt.Errorf("upsert album: %w", err)
	}

	payload := map[string]any{
		"title": spec.title, "description": spec.description,
		"location": spec.location, "shotAt": spec.shotAt, "coverMediaId": mediaID,
	}
	versionID, err := s.upsertVersion(ctx, content.EntityAlbum, spec.id, 1, "approved", payload, &publishedAt)
	if err != nil {
		return err
	}
	if err := s.replaceTags(ctx, versionID, content.ScopePhoto, spec.tags); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE albums SET published_version_id = $2 WHERE id = $1`,
		spec.id, versionID); err != nil {
		return fmt.Errorf("link album version: %w", err)
	}
	return nil
}

func (s *seeder) upsertPhoto(ctx context.Context, id, albumID, mediaID, title, description, location string,
	createdAt time.Time, tags []string, status string, sortOrder int) error {
	var deletedAt *time.Time
	_, err := s.pool.Exec(ctx, `
		INSERT INTO photos (id, album_id, status, sort_order, deleted_at, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		ON CONFLICT (id) DO UPDATE SET album_id = EXCLUDED.album_id, status = EXCLUDED.status,
		    sort_order = EXCLUDED.sort_order, deleted_at = EXCLUDED.deleted_at, updated_at = now()
	`, id, albumID, status, sortOrder, deletedAt, s.ownerID, createdAt)
	if err != nil {
		return fmt.Errorf("upsert photo: %w", err)
	}

	payload := map[string]any{
		"mediaId": mediaID, "title": title, "description": description,
		"location": location, "takenAt": createdAt.Format(time.RFC3339),
	}
	versionStatus := "approved"
	if status == "draft" {
		versionStatus = "draft"
	}
	versionID, err := s.upsertVersion(ctx, content.EntityPhoto, id, 1, versionStatus, payload, &createdAt)
	if err != nil {
		return err
	}
	if err := s.replaceTags(ctx, versionID, content.ScopePhoto, tags); err != nil {
		return err
	}
	var publishedVersionID any
	if status == "published" {
		publishedVersionID = versionID
	}
	if _, err := s.pool.Exec(ctx, `UPDATE photos SET published_version_id = $2 WHERE id = $1`,
		id, publishedVersionID); err != nil {
		return fmt.Errorf("link photo version: %w", err)
	}
	return nil
}

func (s *seeder) upsertVersion(ctx context.Context, entityType, entityID string, no int, status string,
	payload map[string]any, publishedAt *time.Time) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode payload: %w", err)
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO content_versions (
			entity_type, entity_id, version_no, status, payload, published_at, created_by, reviewed_at
		) VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, CASE WHEN $4 = 'approved' THEN now() END)
		ON CONFLICT (entity_type, entity_id, version_no)
		DO UPDATE SET status = EXCLUDED.status, payload = EXCLUDED.payload,
		    published_at = EXCLUDED.published_at
		RETURNING id::text
	`, entityType, entityID, no, status, string(raw), publishedAt, s.ownerID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("upsert content version: %w", err)
	}
	return id, nil
}

func (s *seeder) replaceTags(ctx context.Context, versionID, scope string, names []string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM content_tags WHERE content_version_id = $1`, versionID); err != nil {
		return fmt.Errorf("clear content tags: %w", err)
	}
	for _, name := range names {
		var tagID string
		err := s.pool.QueryRow(ctx, `
			INSERT INTO tags (scope, name) VALUES ($1, $2)
			ON CONFLICT (scope, name) DO UPDATE SET active = true
			RETURNING id::text
		`, scope, name).Scan(&tagID)
		if err != nil {
			return fmt.Errorf("upsert tag %s: %w", name, err)
		}
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO content_tags (content_version_id, tag_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING
		`, versionID, tagID); err != nil {
			return fmt.Errorf("attach tag %s: %w", name, err)
		}
	}
	return nil
}

func (s *seeder) upsertRecommendations(ctx context.Context, items []string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM recommendations`); err != nil {
		return fmt.Errorf("clear recommendations: %w", err)
	}
	for i, item := range items {
		var entityType, entityID string
		for idx := 0; idx < len(item); idx++ {
			if item[idx] == ':' {
				entityType, entityID = item[:idx], item[idx+1:]
				break
			}
		}
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO recommendations (entity_type, entity_id, position, created_by)
			VALUES ($1, $2, $3, $4)
		`, entityType, entityID, i+1, s.ownerID); err != nil {
			return fmt.Errorf("insert recommendation: %w", err)
		}
	}
	return nil
}

func (s *seeder) upsertHomeAlbums(ctx context.Context, albumIDs []string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM home_albums`); err != nil {
		return fmt.Errorf("clear home albums: %w", err)
	}
	for i, albumID := range albumIDs {
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO home_albums (album_id, position)
			VALUES ($1, $2)
		`, albumID, i+1); err != nil {
			return fmt.Errorf("insert home album: %w", err)
		}
	}
	return nil
}

func (s *seeder) ensureMedia(ctx context.Context, id, purpose string, variant int, width, height int) error {
	if !s.opts.ForceMedia {
		var variantsRaw []byte
		err := s.pool.QueryRow(ctx, `SELECT variants FROM media_assets WHERE id = $1`, id).Scan(&variantsRaw)
		if err == nil {
			var variants map[string]media.VariantInfo
			_ = json.Unmarshal(variantsRaw, &variants)
			for _, variant := range variants {
				if _, statErr := s.backend.Stat(ctx, variant.Key); statErr == nil {
					return nil
				}
				break
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check seed media: %w", err)
		}
	}

	data := generatePNG(width, height, variant)
	mimeType, ext := "image/png", ".png"
	if photo, ok := loadSeedPhoto(variant); ok {
		data, mimeType, ext = photo, "image/jpeg", ".jpg"
	}
	key := fmt.Sprintf("private/seed/%s%s", id, ext)
	if _, err := s.backend.Put(ctx, key, bytes.NewReader(data), 50<<20); err != nil {
		return fmt.Errorf("store seed image: %w", err)
	}
	asset := media.Asset{
		ID:               id,
		OwnerID:          s.ownerID,
		Purpose:          purpose,
		StorageKey:       key,
		OriginalFilename: id + ext,
		MimeType:         mimeType,
		FileSize:         int64(len(data)),
		Status:           media.StatusUploading,
	}
	result, err := s.processor.Process(ctx, asset)
	if err != nil {
		return fmt.Errorf("process seed image %s: %w", id, err)
	}
	exifRaw, _ := json.Marshal(result.Exif)
	variantsJSON, _ := json.Marshal(result.Variants)
	_, err = s.pool.Exec(ctx, `
		INSERT INTO media_assets (
			id, owner_id, purpose, storage_key, original_filename, mime_type, file_size,
			width, height, blurhash, status, master_key, exif, variants, processed_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'ready', $11, $12::jsonb, $13::jsonb, now())
		ON CONFLICT (id) DO UPDATE SET storage_key = EXCLUDED.storage_key,
		    original_filename = EXCLUDED.original_filename, mime_type = EXCLUDED.mime_type,
		    file_size = EXCLUDED.file_size, width = EXCLUDED.width, height = EXCLUDED.height,
		    blurhash = EXCLUDED.blurhash, status = 'ready', master_key = EXCLUDED.master_key,
		    exif = EXCLUDED.exif, variants = EXCLUDED.variants, processed_at = now(),
		    updated_at = now()
	`, id, s.ownerID, purpose, key, asset.OriginalFilename, asset.MimeType, len(data),
		result.Width, result.Height, result.Blurhash, result.MasterKey,
		string(exifRaw), string(variantsJSON))
	if err != nil {
		return fmt.Errorf("upsert seed media: %w", err)
	}
	return nil
}

func seedUUID(group, n int) string {
	return fmt.Sprintf("%08d-0000-4000-8000-%012d", group, n)
}

func columnIndex(slug string) int {
	switch slug {
	case "tech":
		return 1
	case "travel":
		return 2
	default:
		return 3
	}
}

func photoColumnIndex(slug string) int {
	switch slug {
	case "street":
		return 1
	case "landscape":
		return 2
	default:
		return 3
	}
}

// bodyIndex strips fenced code blocks and Markdown markers before indexing.
func bodyIndex(markdown string) string {
	var out bytes.Buffer
	inFence := false
	for _, line := range bytes.Split([]byte(markdown), []byte("\n")) {
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("```")) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		trimmed = bytes.TrimLeft(trimmed, "#>-* \t")
		out.Write(trimmed)
		out.WriteByte(' ')
	}
	return string(bytes.TrimSpace(out.Bytes()))
}

// generatePNG draws a deterministic gradient so seed photos have real pixels
// and real derivatives without shipping binary fixtures.
func generatePNG(width, height, variant int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	palettes := [][2]color.RGBA{
		{{R: 24, G: 32, B: 54, A: 255}, {R: 96, G: 84, B: 120, A: 255}},
		{{R: 32, G: 56, B: 72, A: 255}, {R: 168, G: 156, B: 120, A: 255}},
		{{R: 44, G: 36, B: 30, A: 255}, {R: 196, G: 132, B: 92, A: 255}},
		{{R: 18, G: 44, B: 40, A: 255}, {R: 120, G: 176, B: 148, A: 255}},
		{{R: 48, G: 24, B: 44, A: 255}, {R: 184, G: 108, B: 136, A: 255}},
	}
	colors := palettes[variant%len(palettes)]
	for y := 0; y < height; y++ {
		ratio := float64(y) / float64(height)
		row := color.RGBA{
			R: uint8(float64(colors[0].R) + (float64(colors[1].R)-float64(colors[0].R))*ratio),
			G: uint8(float64(colors[0].G) + (float64(colors[1].G)-float64(colors[0].G))*ratio),
			B: uint8(float64(colors[0].B) + (float64(colors[1].B)-float64(colors[0].B))*ratio),
			A: 255,
		}
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, row)
		}
	}
	// A few soft blocks keep the waterfall from looking uniform.
	for i := 0; i < 4; i++ {
		cx := (variant*37 + i*211) % width
		cy := (variant*53 + i*167) % height
		radius := width/6 + (variant%7)*12
		tint := color.RGBA{
			R: uint8(120 + (variant*13+i*29)%120),
			G: uint8(120 + (variant*17+i*31)%120),
			B: uint8(120 + (variant*19+i*23)%120),
			A: 255,
		}
		drawDisc(img, cx, cy, radius, tint)
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func drawDisc(img *image.RGBA, cx, cy, radius int, tint color.RGBA) {
	bounds := img.Bounds()
	for y := cy - radius; y <= cy+radius; y++ {
		if y < bounds.Min.Y || y >= bounds.Max.Y {
			continue
		}
		for x := cx - radius; x <= cx+radius; x++ {
			if x < bounds.Min.X || x >= bounds.Max.X {
				continue
			}
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy > radius*radius {
				continue
			}
			original := img.RGBAAt(x, y)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((int(original.R) + int(tint.R)) / 3),
				G: uint8((int(original.G) + int(tint.G)) / 3),
				B: uint8((int(original.B) + int(tint.B)) / 3),
				A: 255,
			})
		}
	}
}
