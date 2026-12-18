import { Link } from "react-router-dom";
import {
  Bell,
  FileText,
  History as HistoryIcon,
  Mail,
  Settings as SettingsIcon,
  Star,
  ThumbsUp,
  Upload,
  UserRound,
} from "lucide-react";
import { useSession } from "../lib/session";
import { AvatarImage } from "../components/ui";

const entries = [
  { to: (uid: number) => `/u/${uid}`, label: "个人主页", desc: "头像、简介、背景和投稿", icon: UserRound },
  { to: () => "/history", label: "观看历史", desc: "看过的视频和播放进度", icon: HistoryIcon },
  { to: () => "/library?kind=like", label: "点赞", desc: "点过赞的内容", icon: ThumbsUp },
  { to: () => "/library?kind=favorite", label: "收藏", desc: "收藏夹和分组", icon: Star },
  { to: () => "/messages", label: "私信", desc: "一对一对话", icon: Mail },
  { to: () => "/notifications", label: "通知", desc: "回复、评论、关注和规则", icon: Bell },
  { to: () => "/publish", label: "发布视频", desc: "解析源链接后发布", icon: Upload },
  { to: () => "/publish/post", label: "写文字稿", desc: "文字和图文稿件", icon: FileText },
  { to: () => "/settings", label: "账号设置", desc: "画像、密钥、播放和隐私", icon: SettingsIcon },
];

export default function Me() {
  const { current } = useSession();
  if (!current) return null;
  const account = current.account;

  return (
    <div className="me-page">
      <section className="me-card">
        <AvatarImage
          className="me-avatar"
          fallbackClassName="me-avatar me-avatar-fallback"
          name={account.username}
          src={account.avatar_url}
          eager
        />
        <div className="me-copy">
          <span className="kicker">我的</span>
          <h1>{account.username}</h1>
          <p>
            UID {account.uid}
            {account.is_admin ? " · 管理员" : ""}
            {account.email ? ` · ${account.email}` : ""}
          </p>
        </div>
        <Link to={`/u/${account.uid}`} className="btn btn-quiet">
          查看主页
        </Link>
      </section>

      <div className="me-grid">
        {entries.map(({ to, label, desc, icon: Icon }) => (
          <Link key={label} to={to(account.uid)} className="me-tile">
            <span className="me-icon">
              <Icon size={19} strokeWidth={1.6} />
            </span>
            <strong>{label}</strong>
            <span>{desc}</span>
          </Link>
        ))}
      </div>
    </div>
  );
}
