package cliapp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/beilunyang/openhongguo/internal/history"
	"github.com/beilunyang/openhongguo/internal/media"
	"github.com/beilunyang/openhongguo/sdk"
	"github.com/beilunyang/openhongguo/sdk/model"
)

const (
	ExitOK          = 0
	ExitUsage       = 2
	ExitUnavailable = 3
	ExitFailure     = 1
)

// Service is the anonymous catalog and playback surface the CLI calls.
type Service interface {
	Discover(context.Context, sdk.DiscoverOptions) (*sdk.Page[model.SeriesSummary], error)
	Search(context.Context, string, sdk.SearchOptions) (*sdk.Page[model.SeriesSummary], error)
	GetSeries(context.Context, string) (*model.Series, error)
	GetSeriesBatch(context.Context, []string) ([]model.SeriesDetail, error)
	GetAlbum(context.Context, string, sdk.AlbumOptions) (*model.Album, error)
	Seasons(context.Context, string) (*model.Album, error)
	Suggest(context.Context, string) ([]model.Suggestion, error)
	SearchCues(context.Context) ([]string, error)
	HotSearch(context.Context) (*model.HotSearch, error)
	NewReleases(context.Context, sdk.NewReleaseQuery) (*model.NewReleasePage, error)
	Person(context.Context, string) (*model.Person, error)
	PersonWorks(context.Context, string, string) (*model.WorkPage, error)
	SeriesRecommend(context.Context, string) (*model.Recommend, error)
	ShortFilterPanel(context.Context, string) ([]model.FilterRow, error)
	ShortFilter(context.Context, sdk.ShortFilterQuery) (*model.ShortFilterPage, error)
	Ranking(context.Context, string, string) (*model.Ranking, error)
	RankRows(context.Context, string, int) (*model.Ranking, error)
	RankGroups(context.Context) ([]model.RankList, error)
	ShortRank(context.Context, sdk.ShortRankQuery) (*model.ShortRanking, error)
	Categories(context.Context, string) (*model.CategoryPage, error)
	CategoryLanding(context.Context, string, sdk.LandingOptions) (*model.CategoryPage, error)
	ListEpisodes(context.Context, string, sdk.EpisodeOptions) (*sdk.Page[model.Episode], error)
	ListDanmaku(context.Context, string, string, sdk.DanmakuOptions) (*model.DanmakuPage, error)
	ResolvePlayback(context.Context, string, sdk.PlaybackOptions) (*model.Playback, error)
}

// Media plays a resolved stream with an external player, saves it, or
// rewrites a protected stream into a clear file with a caller-supplied key.
type Media interface {
	Open(ctx context.Context, url, player string) error
	Save(ctx context.Context, url, path string) (int64, error)
	Decrypt(ctx context.Context, url, audio, key, path string, limitSeconds int) (int64, error)
	// Play plays a stream without writing a file, decrypting it with
	// req.Key when set, and reports where playback stopped and whether the
	// viewer asked for another episode. It returns media.ErrStopped when the
	// player is closed before the end and media.ErrNeedsFile when the player
	// can only open a decrypted file.
	Play(ctx context.Context, req media.Request) (media.Result, error)
}

// ProfileStore is the local anonymous profile.
type ProfileStore interface {
	Load(context.Context) (*sdk.DeviceProfile, error)
	Reset(context.Context) error
}

// WatchHistory remembers the last episode played per series.
type WatchHistory interface {
	Get(ctx context.Context, seriesID string) (history.Entry, bool, error)
	Record(ctx context.Context, e history.Entry) error
	List(ctx context.Context) ([]history.Entry, error)
	Clear(ctx context.Context) error
}

// Dependencies wires the CLI to the shipped SDK. History is optional; without
// it playback is not remembered and --resume is unavailable.
type Dependencies struct {
	Service  Service
	Profiles ProfileStore
	Media    Media
	History  WatchHistory
	// Stdin answers the --pick prompt.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
}

// Run executes one anonymous CLI invocation.
func Run(ctx context.Context, args []string, d Dependencies) int {
	if d.Stdout == nil {
		d.Stdout = io.Discard
	}
	if d.Stderr == nil {
		d.Stderr = io.Discard
	}
	if err := rejectAccountFlags(args); err != nil {
		fmt.Fprintln(d.Stderr, "ohg:", err)
		return ExitUsage
	}
	err := dispatch(ctx, args, d)
	if err == nil {
		return ExitOK
	}
	fmt.Fprintln(d.Stderr, "ohg:", strings.TrimPrefix(err.Error(), "openhongguo: "))
	if errors.Is(err, errUsage) {
		return ExitUsage
	}
	if errors.Is(err, sdk.ErrSignerUnavailable) || errors.Is(err, sdk.ErrDRMProtected) || errors.Is(err, sdk.ErrAuthenticationRequired) || errors.Is(err, sdk.ErrAnonymousLimited) {
		return ExitUnavailable
	}
	return ExitFailure
}

var errUsage = errors.New("invalid arguments")

func usage(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errUsage, fmt.Sprintf(format, args...))
}

func rejectAccountFlags(args []string) error {
	for _, arg := range args {
		name := strings.TrimLeft(arg, "-")
		name = strings.SplitN(name, "=", 2)[0]
		switch strings.ToLower(name) {
		case "login", "password", "token", "cookie", "session", "username":
			return usage("account login is not available")
		}
	}
	return nil
}

func dispatch(ctx context.Context, args []string, d Dependencies) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintln(d.Stdout, helpText)
		return nil
	}
	switch args[0] {
	case "discover":
		return cmdDiscover(ctx, args[1:], d)
	case "search":
		return cmdSearch(ctx, args[1:], d)
	case "info":
		return cmdInfo(ctx, args[1:], d)
	case "episodes":
		return cmdEpisodes(ctx, args[1:], d)
	case "play":
		return cmdPlay(ctx, args[1:], d)
	case "landing":
		return cmdLanding(ctx, args[1:], d)
	case "category":
		return cmdCategory(ctx, args[1:], d)
	case "rank":
		return cmdRank(ctx, args[1:], d)
	case "filter":
		return cmdFilter(ctx, args[1:], d)
	case "related":
		return cmdRelated(ctx, args[1:], d)
	case "hot":
		return cmdHot(ctx, args[1:], d)
	case "new":
		return cmdNew(ctx, args[1:], d)
	case "person":
		return cmdPerson(ctx, args[1:], d)
	case "cues":
		return cmdCues(ctx, args[1:], d)
	case "suggest":
		return cmdSuggest(ctx, args[1:], d)
	case "seasons":
		return cmdSeasons(ctx, args[1:], d)
	case "album":
		return cmdAlbum(ctx, args[1:], d)
	case "device":
		return cmdDevice(ctx, args[1:], d)
	case "history":
		return cmdHistory(ctx, args[1:], d)
	case "continue":
		return cmdContinue(ctx, args[1:], d)
	case "download":
		return cmdDownload(ctx, args[1:], d)
	case "danmaku":
		return cmdDanmaku(ctx, args[1:], d)
	default:
		return usage("unknown command %q", args[0])
	}
}

const helpText = `ohg — anonymous short-drama catalog and playback

  ohg discover [--channel 推荐|找剧|首页真人剧|首页漫剧|电影|听书|小说|社区|漫画|大视听|经典|知识|漫剧|真人剧]
               [--cursor TOKEN] [--all [--pages N]] [--json]
  ohg search <keyword> [--tab 综合|剧集|视频|讨论|小说|用户|听书] [--page-size N] [--cursor OFFSET]
              [--filter 真人剧|漫剧|AI剧|影视剧|未看过]... [--all [--pages N]] [--json]
  ohg info <series-id>... [--json]
  ohg episodes <series-id> [--json]
  ohg album <album-id> [--json]
  ohg seasons <series-id> [--json]
  ohg rank --shorts [--content ID] [--board ID] [--cursor C] [--json]

    ┌─────────────────────────┬────────────────────────────────┐
    │ [--content ID]          │ [--board ID]                   │
    ├─────────────────────────┼────────────────────────────────┤
    │ all=全部                │ ranklist_hot_sc=推荐榜*        │
    │                         │ ranklist_hot_play_sc=热播榜    │
    │                         │ ranklist_prestige=臻果榜       │
    │                         │ ranklist_new_rank_sc=新剧榜    │
    │                         │ ranklist_subscribe=预约榜      │
    │                         │ ranklist_hot_search_sc=热搜榜  │
    │                         │ ranklist_chase_update=追更榜   │
    │                         │ ranklist_must_watch=必看榜     │
    │                         │ ranklist_followed=收藏榜       │
    ├─────────────────────────┼────────────────────────────────┤
    │ series_album=系列剧     │ series_album_hot_sc=推荐榜*    │
    │                         │ series_album_new_rank=新季榜   │
    ├─────────────────────────┼────────────────────────────────┤
    │ comic_series_rank=漫剧  │ comic_series_hot_rank=推荐榜*  │
    │                         │ comic_series_hot_play=热播榜   │
    │                         │ comic_series_prestige=臻果榜   │
    │                         │ comic_series_new_rank=新剧榜   │
    │                         │ comic_series_subscribe=预约榜  │
    │                         │ comic_series_hot_search=热搜榜 │
    ├─────────────────────────┼────────────────────────────────┤
    │ human=真人剧            │ human_hot_sc=推荐榜*           │
    │                         │ human_hot_play=热播榜          │
    │                         │ human_prestige=臻果榜          │
    │                         │ human_new_rank=新剧榜          │
    │                         │ human_subscribe=预约榜         │
    │                         │ human_hot_search=热搜榜        │
    │                         │ human_must_watch=必看榜        │
    │                         │ human_followed=收藏榜          │
    ├─────────────────────────┼────────────────────────────────┤
    │ ai_playlet=AI剧         │ ai_playlet_hot_sc=推荐榜*      │
    │                         │ ai_playlet_hot_play=热播榜     │
    │                         │ ai_playlet_prestige=臻果榜     │
    │                         │ ai_playlet_new_rank=新剧榜     │
    │                         │ ai_playlet_subscribe=预约榜    │
    │                         │ ai_playlet_hot_search=热搜榜   │
    │                         │ ai_playlet_must_watch=必看榜   │
    │                         │ ai_playlet_followed=收藏榜     │
    ├─────────────────────────┼────────────────────────────────┤
    │ ranklist_celebrity=演员 │ ranklist_series_actor=剧星榜*  │
    │                         │ ranklist_actor_fans=星光榜     │
    └─────────────────────────┴────────────────────────────────┘

  示例

    ┌──────────────────────────────────────────────────────────┬────────────────────┐
    │ 命令                                                     │ 作用               │
    ├──────────────────────────────────────────────────────────┼────────────────────┤
    │ ohg rank --shorts --content human --board human_new_rank │ 显示真人剧的新剧榜 │
    └──────────────────────────────────────────────────────────┴────────────────────┘

  不填 --board 时，使用带 * 的默认榜；结果开头的 content / board 两行，
  会列出当前内容下实际可选的榜单。
  ohg rank [--groups] [--cell ID] [--offset N] [--json]
  ohg rank --activity ID [--list ID] [--json]
  ohg filter --panel [--genre short_play|comic_series|ai_series] [--json]
  ohg filter [--genre G] [--filter KEY=VALUE]... [--cursor C] [--json]
  ohg related <series-id> [--json]
  ohg suggest <prefix> [--json]
  ohg hot [--json]
  ohg new [--date YYYYMMDD] [--cursor C] [--json]
  ohg person <user-id> [--cursor C] [--json]
  ohg cues [--json]
  ohg category <category-id> [--json]
  ohg landing <category-id> [--tab 8|1|0] [--filter KEY=VALUE]... [--cursor OFFSET] [--json]

    ┌────────────────┬──────────────────────────────────────────────┐
    │ [--filter KEY] │ [说明与可选值]                               │
    ├────────────────┼──────────────────────────────────────────────┤
    │ book_status    │ 完结状态                                     │
    │                │ 2=全部                                       │
    │                │ 0=完结                                       │
    │                │ 1=连载中                                     │
    │                │ 3=今日更新                                   │
    ├────────────────┼──────────────────────────────────────────────┤
    │ sort_by        │ 排序方式                                     │
    │                │ 0=综合                                       │
    │                │ 24=热门                                      │
    │                │ 76=最新                                      │
    │                │ 12=评分                                      │
    ├────────────────┼──────────────────────────────────────────────┤
    │ sub_category   │ 子题材：大类下更细的题材，如末日求生、囤物资 │
    │                │ 可选题材随大类不同；先跑 landing <大类id>    │
    │                │ 看 sub_category 行“题材=编号”，填编号      │
    │                │ 即 --filter sub_category=编号；0=全部        │
    ├────────────────┼──────────────────────────────────────────────┤
    │ word_type      │ 字数区间                                     │
    │                │ 0=全部                                       │
    │                │ 1=100万字以下                                │
    │                │ 2=100万-300万                                │
    │                │ 3=300万以上                                  │
    └────────────────┴──────────────────────────────────────────────┘

  <category-id> 取值（实测样本，编号不连续；以 landing <id> 返回的分类名为准）：

  ┌────────────────────────────────────────────────────────────────────────────────────┐
  │                               [<category-id> 分类名]                               │
  ├────────────────┬────────────────┬────────────────┬────────────────┬────────────────┤
  │ 1=都市         │ 2=都市生活     │ 3=现代言情     │ 4=校园         │ 5=古代言情     │
  │ 6=奇幻         │ 7=玄幻         │ 8=科幻末世     │ 9=仙侠         │ 10=悬疑        │
  │ 11=乡村        │ 12=历史        │ 13=军事        │ 15=体育        │ 16=武侠        │
  │ 19=系统        │ 21=修真        │ 23=种田        │ 24=快穿        │ 25=赘婿        │
  │ 27=战神赘婿    │ 28=萌宝        │ 30=宠妻        │ 31=其他        │ 32=幻想言情    │
  │ 34=婚恋        │ 39=二次元      │ 40=海岛        │ 42=奶爸        │ 44=空间        │
  │ 45=影视小说    │ 46=诗歌散文    │ 47=文学小说    │ 48=生活        │ 50=社会科学    │
  │ 51=名著经典    │ 52=科技        │ 53=经济管理    │ 54=教育        │ 56=成功励志    │
  │ 57=游戏动漫    │ 61=推理        │ 62=文化历史    │ 66=洪荒        │ 67=三国        │
  │ 68=末世        │ 69=直播        │ 70=无限流      │ 71=诸天万界    │ 72=兽世        │
  │ 73=大唐        │ 74=宠物        │ 75=外卖        │ 76=清穿        │ 77=星际        │
  │ 78=美食        │ 79=年代        │ 80=剑道        │ 81=盗墓        │ 82=学霸        │
  │ 83=公主        │ 84=皇后        │ 85=王妃        │ 87=皇叔        │ 88=嫡女        │
  │ 89=精灵        │ 90=天才        │ 91=多女主      │ 93=扮猪吃虎    │ 94=团宠        │
  │ 95=虐文        │ 97=战争        │ 98=中国名著    │ 99=外国名著    │ 110=评书       │
  │ 111=相声       │ 113=戏曲       │ 114=小品       │ 115=佛学       │ 116=国学       │
  │ 118=文化       │ 119=搞笑段子   │ 120=影视       │ 121=娱乐       │ 124=都市修真   │
  │ 125=家庭       │ 126=明朝       │ 127=职场       │ 128=郭德纲     │ 132=名著解读   │
  │ 133=纪录       │ 134=艺术       │ 135=哲学       │ 136=自然科学   │ 143=投资理财   │
  │ 144=沟通表达   │ 145=职业职场   │ 146=心理       │ 157=综艺       │ 158=旅游       │
  │ 159=健康养生   │ 165=悬疑推理   │ 166=科幻小说   │ 168=青春文学   │ 171=京剧       │
  │ 172=越剧       │ 173=黄梅戏     │ 174=评剧       │ 175=豫剧       │ 176=昆曲       │
  │ 182=古风       │ 193=体育竞技   │ 198=广播剧     │ 201=单田芳     │ 202=刘兰芳     │
  │ 203=田连元     │ 204=袁阔成     │ 206=战争史     │ 207=名人传     │ 208=秦汉       │
  │ 209=魏晋南北朝 │ 210=唐宋       │ 211=明清       │ 212=中国史     │ 213=近现代     │
  │ 214=世界史     │ 220=儿童文学   │ 222=儿童英语   │ 223=科普       │ 224=国学历史   │
  │ 225=胎教早教   │ 226=产后护理   │ 227=孕期保健   │ 228=亲子健康   │ 229=情感故事   │
  │ 230=美文       │ 231=女性       │ 232=夜话       │ 233=心理健康   │ 234=婚姻       │
  │ 236=散文戏剧   │ 237=社科       │ 238=经管商业   │ 239=励志成功   │ 240=美食烹饪   │
  │ 241=历史文化   │ 247=医术       │ 248=玄幻言情   │ 250=古言日常   │ 253=古言脑洞   │
  │ 257=玄幻脑洞   │ 258=传统玄幻   │ 259=奇幻仙侠   │ 261=都市日常   │ 262=都市脑洞   │
  │ 263=都市种田   │ 265=先婚后爱   │ 266=马甲       │ 267=现言脑洞   │ 268=现言复仇   │
  │ 272=历史脑洞   │ 273=历史古代   │ 274=两性       │ 275=双男主     │ 291=宗教       │
  │ 297=青春       │ 299=励志       │ 302=动作       │ 303=喜剧       │ 304=爱情       │
  │ 306=战争片     │ 307=家庭片     │ 308=古装       │ 309=武侠片     │ 310=奇幻片     │
  │ 311=历史片     │ 312=伦理       │ 313=科幻片     │ 314=恐怖       │ 315=悬疑片     │
  │ 316=剧情       │ 317=军旅       │ 318=都市片     │ 319=动画       │ 320=文艺       │
  │ 321=其他视频   │ 322=惊悚       │ 323=历史短故事 │ 324=战争短故事 │ 325=自然探险   │
  │ 326=现实生活   │ 345=高等教育   │ 367=奥特同人   │ 368=火影       │ 369=反派       │
  │ 370=海贼       │ 371=神奇宝贝   │ 372=网游       │ 373=西游衍生   │ 374=漫威       │
  │ 376=龙珠       │ 377=大秦       │ 378=女帝       │ 379=求生       │ 381=聊天群     │
  │ 382=穿书       │ 383=九叔       │ 384=无敌       │ 385=校花       │ 387=青梅竹马   │
  │ 388=女扮男装   │ 389=单女主     │ 390=民国       │ 391=无女主     │ 392=无CP       │
  │ 395=现言甜宠   │ 396=都市青春   │ 397=外国文学   │ 398=古代文学   │ 399=当代文学   │
  │ 400=现实小说   │ 401=文学理论   │ 402=中国历史   │ 403=世界历史   │ 404=历史传记   │
  │ 405=人文社科   │ 406=哲学宗教   │ 407=心理学     │ 408=政治军事   │ 409=人物传记   │
  │ 410=个人成长   │ 411=思维智商   │ 412=人际交往   │ 413=文化艺术   │ 414=孕产       │
  │ 415=亲子家教   │ 416=保健养生   │ 417=运动健身   │ 418=时尚美妆   │ 419=美食休闲   │
  │ 420=家居旅游   │ 421=风水占卜   │ 423=经典国学   │ 425=搞笑       │ 428=萌宠       │
  │ 439=古风爱情   │ 445=相声评书   │ 446=新闻       │ 447=人文       │ 448=亲子       │
  │ 449=学习成长   │ 450=情感       │ 452=架空       │ 453=开局       │ 454=可盐可甜   │
  │ 455=天作之合   │ 456=情有独钟   │ 458=护短       │ 459=古灵精怪   │ 460=独宠       │
  │ 461=群穿       │ 462=古穿今     │ 463=今穿古     │ 464=异世穿越   │ 465=综漫       │
  │ 466=闪婚       │ 467=隐婚       │ 468=冰山       │ 469=双面       │ 470=替身       │
  │ 471=契约婚姻   │ 473=豪门世家   │ 474=日久生情   │ 475=破镜重圆   │ 476=双向奔赴   │
  │ 477=一见钟情   │ 478=强强       │ 479=带球跑     │ 480=逃婚       │ 481=虐恋情深   │
  │ 482=暗恋       │ 483=相爱相杀   │ 484=HE         │ 485=职场商战   │ 486=明星       │
  │ 487=医生       │ 488=律师       │ 489=现言萌宝   │ 490=厨娘       │ 491=毒医       │
  │ 492=将军       │ 493=钓鱼       │ 494=囤物资     │ 495=四合院     │ 496=国运       │
  │ 497=武将       │ 498=皇帝       │ 500=断层       │ 501=宋朝       │ 502=贵族       │
  │ 503=清朝       │ 504=抗战谍战   │ 505=破案       │ 506=神探       │ 507=谍战       │
  │ 508=电竞       │ 509=游戏主播   │ 510=绝地逃生   │ 511=东方玄幻   │ 512=异世大陆   │
  │ 513=高武世界   │ 514=灵气复苏   │ 515=末日求生   │ 516=都市异能   │ 517=修仙       │
  │ 520=大佬       │                │                │                │                │
  └────────────────┴────────────────┴────────────────┴────────────────┴────────────────┘

  --tab: 8=全部（默认） 1=男生 0=女生；--cursor 为上一页返回的偏移量。
  ohg play <series-id|title> [--pick] [--episode N | --resume] [--autoplay]
                          [--quality best|worst|360p|480p|540p|720p|1080p]
                          [--player auto|mpv|ffplay|vlc|open|xdg-open] [--url] [--json]
                          [--download PATH] [--key HEX] [--preview SECONDS] [--no-decrypt]
  ohg continue [play flags]
  ohg download <series-id|title> [--pick] [--episodes 1-10,12] [--dir PATH]
                          [--jobs N] [--quality Q]
  ohg danmaku <series-id|title> [--pick] [--episode N] [--json]
  ohg history [--json]
  ohg history clear
  ohg device show
  ohg device reset

Every command is anonymous. There is no login.
-------
所有命令都使用匿名设备，不需要登录。

play, download and danmaku take a series ID or a title. A title is searched
and the best match is used; --pick lists the matches to choose from.
-------
play、download、danmaku 接受短剧 ID 或剧名。给剧名时会先搜索，用最匹配的
结果；加 --pick 列出搜索结果供选择。

play resolves the service media model and streams it without writing a
file: ffplay and mpv decrypt a cenc-aes-ctr stream themselves, so seeking
works; vlc reads an ffmpeg-decrypted pipe; with open/xdg-open the episode is
decrypted to a temp file first. The content key is recovered from the
model's wrapped key material, or taken from --key HEX / OHG_CENC_KEY.
ffmpeg is required for decryption outside ffplay and mpv.
--download PATH saves one episode; --preview SECONDS plays or saves only the
leading seconds; --no-decrypt reports the protected model and stops.
-------
play 解析媒体信息后，边下边播，不把分集写入磁盘：ffplay、mpv 自己解密
cenc-aes-ctr 流，可以拖动进度；vlc 读取 ffmpeg 解密后的数据流；
open/xdg-open 则先把分集解密到临时文件。内容密钥从媒体信息的包裹密钥
中提取，也可用 --key HEX 或环境变量 OHG_CENC_KEY 指定；除 ffplay、mpv
外，解密都需要 ffmpeg。
--download PATH 保存当前一集；--preview SECONDS 只播放或保存开头指定
秒数；--no-decrypt 只输出受保护的媒体信息然后停止，不解密。

--autoplay continues with the next episode when one ends, until the last
episode, until the player is closed early, or until Ctrl-C. In mpv, > and <
switch to the next and previous episode at any time.
Playback is remembered per series, including where an episode was left.
--resume continues from there, or from the episode after the last one
watched to the end; continue resumes the most recent series.
-------
--autoplay 在一集结束后自动接下一集，直到最后一集、提前关闭播放器或
按 Ctrl-C。mpv 中可随时按 > 切下一集、< 切上一集。每部短剧的播放进度
都会记住，包括看到哪一处。
--resume 从上次停止处继续；若上一集已看完，则从下一集继续。
continue 续播最近看过的短剧。

download saves every listed episode (default: all) as 第NNN集.mp4 under
--dir (default: the series title), --jobs at a time (default 3). Episodes
already saved are skipped, so an interrupted download can be run again.
-------
download 把列出的每一集（默认全部）保存到 --dir 目录（默认目录名为
剧名），文件名 第NNN集.mp4；--jobs 是并发数（默认 3）。已保存的分集
自动跳过，下载中断后可重跑同一条命令继续。

danmaku prints the 弹幕 of one episode (default: the first) as play time and
text. The service serves a selection of them, which differs between devices.
-------
danmaku 输出某一集（默认第 1 集）的弹幕，每行是出现时间和内容。服务端
只下发一部分弹幕，不同设备拿到的条数也不一样。`

func requireService(d Dependencies) error {
	if d.Service == nil {
		return errors.New("service is not configured")
	}
	return nil
}

func usageFrom(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.HasPrefix(msg, "unknown discover channel") || strings.HasPrefix(msg, "unknown search tab") || strings.HasPrefix(msg, "search filters apply") || strings.HasSuffix(msg, "cursor is not verified") {
		return usage("%s", msg)
	}
	return err
}

func cmdDevice(ctx context.Context, args []string, d Dependencies) error {
	if len(args) != 1 {
		return usage("device needs show or reset")
	}
	if d.Profiles == nil {
		return errors.New("profile store is not configured")
	}
	switch args[0] {
	case "show":
		p, err := d.Profiles.Load(ctx)
		if err != nil {
			return err
		}
		return printValue(d.Stdout, p, false)
	case "reset":
		return d.Profiles.Reset(ctx)
	default:
		return usage("unknown device command %q", args[0])
	}
}

func cmdHistory(ctx context.Context, args []string, d Dependencies) error {
	if d.History == nil {
		return errors.New("watch history is not configured")
	}
	if len(args) == 1 && args[0] == "clear" {
		return d.History.Clear(ctx)
	}
	f, err := parseFlags(args)
	if err != nil {
		return err
	}
	if len(f.rest) != 0 {
		return usage("history takes no arguments other than clear")
	}
	entries, err := d.History.List(ctx)
	if err != nil {
		return err
	}
	return printValue(d.Stdout, entries, f.json)
}

func validateID(raw string) (string, error) {
	if raw == "" {
		return "", usage("missing series ID")
	}
	if strings.Contains(raw, "://") {
		return "", usage("share links are not supported; use a series ID")
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return "", usage("series ID must be numeric")
		}
	}
	if len(raw) < 4 || len(raw) > 25 {
		return "", usage("series ID must be 4-25 digits")
	}
	return raw, nil
}

// usageFromID turns a malformed ID or cursor into a usage error.
func usageFromID(err error) error {
	if msg := err.Error(); strings.HasPrefix(msg, "invalid user ID") || strings.HasPrefix(msg, "the cursor belongs") || strings.HasSuffix(msg, "cursor is not valid") {
		return usage("%s", msg)
	}
	return err
}
