import { useCallback, useEffect, useState } from "react";
import {
  ApiError,
  apiRequest,
  type Candidate,
  type HomeAlbumItem,
  type HomeAlbumSettings,
} from "../api";

const EMPTY_SETTINGS: HomeAlbumSettings = {
  title: "留下的光",
  subtitle: "",
  description: "",
  count: 3,
  items: [],
};

export function HomeAlbumsPage() {
  const [settings, setSettings] = useState<HomeAlbumSettings>(EMPTY_SETTINGS);
  const [albums, setAlbums] = useState<Candidate[]>([]);
  const [pickAlbum, setPickAlbum] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [current, albumList] = await Promise.all([
        apiRequest<HomeAlbumSettings>("/api/v1/admin/home-albums"),
        apiRequest<{ items: Candidate[] }>("/api/v1/admin/home-albums/candidates"),
      ]);
      setSettings({
        ...EMPTY_SETTINGS,
        ...current,
        items: current.items ?? [],
      });
      setAlbums(albumList.items);
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "加载首页相册配置失败");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function albumTitle(item: HomeAlbumItem): string {
    return albums.find((entry) => entry.entityId === item.albumId)?.title ?? item.albumId.slice(0, 8);
  }

  function addItem() {
    if (!pickAlbum) {
      return;
    }
    if (settings.items.some((item) => item.albumId === pickAlbum)) {
      setError("该相册已在列表中");
      return;
    }
    if (settings.items.length >= 12) {
      setError("最多只能选择 12 个相册");
      return;
    }
    setSettings((current) => ({
      ...current,
      items: [
        ...current.items,
        {
          position: current.items.length + 1,
          albumId: pickAlbum,
          title: "",
          subtitle: "",
          description: "",
        },
      ],
    }));
    setPickAlbum("");
    setError("");
  }

  function moveItem(from: number, to: number) {
    if (to < 0 || to >= settings.items.length || from === to) {
      return;
    }
    const next = [...settings.items];
    const [item] = next.splice(from, 1);
    next.splice(to, 0, item);
    setSettings((current) => ({
      ...current,
      items: next.map((entry, index) => ({ ...entry, position: index + 1 })),
    }));
  }

  function updateItem(index: number, patch: Partial<HomeAlbumItem>) {
    setSettings((current) => ({
      ...current,
      items: current.items.map((entry, position) =>
        position === index ? { ...entry, ...patch } : entry,
      ),
    }));
  }

  function removeItem(index: number) {
    setSettings((current) => ({
      ...current,
      items: current.items
        .filter((_, position) => position !== index)
        .map((entry, position) => ({ ...entry, position: position + 1 })),
    }));
  }

  const overflow = settings.items.length > settings.count;

  async function save() {
    if (!settings.title.trim()) {
      setError("区块主标题不能为空");
      return;
    }
    if (overflow) {
      setError("已选相册超过显示数量，请减少选择或调大数量");
      return;
    }
    setBusy(true);
    setError("");
    setMessage("");
    try {
      await apiRequest("/api/v1/admin/home-albums", {
        method: "PUT",
        body: JSON.stringify({
          title: settings.title.trim(),
          subtitle: settings.subtitle.trim(),
          description: settings.description.trim(),
          count: settings.count,
          items: settings.items.map((item, index) => ({
            position: index + 1,
            albumId: item.albumId,
            title: item.title.trim(),
            subtitle: item.subtitle.trim(),
            description: item.description.trim(),
          })),
        }),
      });
      setMessage("首页相册配置已保存，公开首页下次构建后生效");
      await load();
    } catch (caught) {
      setError(caught instanceof ApiError ? caught.message : "保存失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="page">
      <header className="page-head">
        <div>
          <span className="eyebrow">CURATION</span>
          <h1>首页相册</h1>
          <p className="subtitle">
            设置首页相册区的文案、显示数量与入选相册。数量是上限，不会自动补位；设为 0 时整块隐藏。
          </p>
        </div>
      </header>

      {error ? <div className="alert">{error}</div> : null}
      {message ? <div className="notice">{message}</div> : null}

      {loading ? (
        <p className="muted">加载中…</p>
      ) : (
        <div className="reco-layout">
          <div className="panel">
            <h2>区块文案</h2>
            <label className="field">
              <span>主标题</span>
              <input
                type="text"
                maxLength={40}
                value={settings.title}
                onChange={(event) =>
                  setSettings((current) => ({ ...current, title: event.target.value }))
                }
              />
            </label>
            <label className="field">
              <span>副标题</span>
              <input
                type="text"
                maxLength={60}
                value={settings.subtitle}
                onChange={(event) =>
                  setSettings((current) => ({ ...current, subtitle: event.target.value }))
                }
              />
            </label>
            <label className="field">
              <span>简介</span>
              <textarea
                rows={3}
                maxLength={200}
                value={settings.description}
                onChange={(event) =>
                  setSettings((current) => ({ ...current, description: event.target.value }))
                }
              />
            </label>

            <h2>显示数量</h2>
            <label className="field">
              <span>最多显示几张卡片（0–12，0 为隐藏）</span>
              <input
                type="number"
                min={0}
                max={12}
                value={settings.count}
                onChange={(event) => {
                  const count = Number(event.target.value);
                  setSettings((current) => ({ ...current, count: Number.isNaN(count) ? 0 : count }));
                }}
              />
            </label>
            <p className="muted small-text">
              已选 {settings.items.length} / {settings.count}，超出的相册不会出现在首页。
            </p>

            <h2>添加相册</h2>
            <div className="add-row">
              <select value={pickAlbum} onChange={(event) => setPickAlbum(event.target.value)}>
                <option value="">选择相册</option>
                {albums.map((item) => (
                  <option key={item.entityId} value={item.entityId}>
                    {item.title || item.entityId.slice(0, 8)}
                  </option>
                ))}
              </select>
              <button type="button" className="btn small" onClick={addItem}>
                添加相册
              </button>
            </div>
            <p className="muted small-text">只能选择当前公开可见、且至少有一张公开照片的相册。</p>

            <button type="button" className="btn primary" disabled={busy || overflow} onClick={() => void save()}>
              {busy ? "保存中…" : "保存配置"}
            </button>
          </div>

          <div className="panel">
            <h2>入选相册与卡片文案</h2>
            <p className="muted small-text">
              顺序即首页展示顺序。卡片主标题、副标题、简介留空时，分别取相册标题、拍摄地点和相册描述。
            </p>
            <ul className="reco-list">
              {settings.items.map((item, index) => (
                <li className="home-album-item" key={item.albumId}>
                  <div className="home-album-head">
                    <span className="reco-position">{index + 1}</span>
                    <strong>{albumTitle(item)}</strong>
                    <span className="actions">
                      <button type="button" className="btn tiny" onClick={() => moveItem(index, index - 1)}>
                        ↑
                      </button>
                      <button type="button" className="btn tiny" onClick={() => moveItem(index, index + 1)}>
                        ↓
                      </button>
                      <button type="button" className="btn tiny danger" onClick={() => removeItem(index)}>
                        移除
                      </button>
                    </span>
                  </div>
                  <div className="home-album-copy">
                    <label className="field">
                      <span>主标题</span>
                      <input
                        type="text"
                        maxLength={40}
                        placeholder={albumTitle(item)}
                        value={item.title}
                        onChange={(event) => updateItem(index, { title: event.target.value })}
                      />
                    </label>
                    <label className="field">
                      <span>副标题</span>
                      <input
                        type="text"
                        maxLength={60}
                        placeholder="留空使用拍摄地点"
                        value={item.subtitle}
                        onChange={(event) => updateItem(index, { subtitle: event.target.value })}
                      />
                    </label>
                    <label className="field">
                      <span>简介</span>
                      <textarea
                        rows={2}
                        maxLength={120}
                        placeholder="留空使用相册描述"
                        value={item.description}
                        onChange={(event) => updateItem(index, { description: event.target.value })}
                      />
                    </label>
                  </div>
                </li>
              ))}
              {settings.items.length === 0 ? (
                <li className="empty">
                  {settings.count === 0 ? "显示数量为 0，首页将隐藏相册区" : "还没有选择相册"}
                </li>
              ) : null}
            </ul>
            {overflow ? (
              <div className="alert">已选相册超过显示数量，请减少选择或调大数量后再保存。</div>
            ) : null}
          </div>
        </div>
      )}
    </section>
  );
}
