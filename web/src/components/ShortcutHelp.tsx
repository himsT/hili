import { Modal } from "./ui";

const rows = [
  ["⌘ K / Ctrl K", "聚焦搜索框"],
  ["?", "打开这个快捷键列表"],
  ["Esc", "关闭菜单或弹窗"],
  ["Space", "播放 / 暂停"],
  ["← / →", "后退 / 前进 5 秒"],
  ["↑ / ↓", "调音量"],
  ["F", "进入 / 退出全屏（含弹幕）"],
  ["T", "进入 / 退出剧场模式"],
  ["M", "静音 / 取消静音"],
  ["Ctrl / ⌘ Enter", "发表评论或回复"],
  ["Esc", "关闭回复框"],
];

export function ShortcutHelp({ onClose }: { onClose: () => void }) {
  return (
    <Modal title="键盘快捷键" onClose={onClose}>
      <div className="shortcut-list">
        {rows.map(([key, label]) => (
          <div className="shortcut-row" key={key}>
            <kbd>{key}</kbd>
            <span>{label}</span>
          </div>
        ))}
      </div>
      <p className="hint" style={{ marginTop: 12 }}>
        播放器快捷键由 Video.js 提供，点击播放器后生效；HLS 使用原生视频控件。
      </p>
    </Modal>
  );
}
