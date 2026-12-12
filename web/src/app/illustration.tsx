export function Definitions() {
  return (
    <svg aria-hidden="true" width="0" height="0" style={{ position: "absolute" }}>
      <defs>
        <linearGradient id="ink" x1="0" y1="0" x2=".92" y2="1" gradientUnits="objectBoundingBox">
          <stop stopColor="#ac9aff" />
          <stop offset=".43" stopColor="#6644f0" />
          <stop offset="1" stopColor="#3722b6" />
        </linearGradient>
        <linearGradient id="skyInk" x1="0" y1="1" x2=".6" y2=".04" gradientUnits="objectBoundingBox">
          <stop stopColor="#3f22b6" />
          <stop offset=".52" stopColor="#7760fa" />
          <stop offset=".98" stopColor="#b8adff" />
        </linearGradient>
        <radialGradient id="core" cx=".25" cy=".2" r=".95">
          <stop stopColor="#d1c2ff" />
          <stop offset=".47" stopColor="#926af5" />
          <stop offset="1" stopColor="#4d2bd7" />
        </radialGradient>
        <symbol id="brandMark" viewBox="0 0 100 100">
          <g fill="none" strokeWidth="10">
            <ellipse cx="50" cy="50" rx="47" ry="19" transform="rotate(-43 50 50)" stroke="url(#ink)" />
            <ellipse cx="50" cy="50" rx="47" ry="19" transform="rotate(43 50 50)" stroke="url(#skyInk)" />
            <path d="M3 50a47 19 0 0 0 94 0" transform="rotate(-43 50 50)" stroke="url(#ink)" />
          </g>
          <circle cx="50" cy="50" r="10" fill="url(#core)" />
        </symbol>
        <linearGradient id="fade">
          <stop stopColor="#9984ed" stopOpacity="0" />
          <stop offset=".16" stopColor="#a892f8" stopOpacity=".30" />
          <stop offset=".42" stopColor="#a18cf7" stopOpacity=".04" />
          <stop offset=".58" stopColor="#a18cf7" stopOpacity=".04" />
          <stop offset=".84" stopColor="#a892f8" stopOpacity=".30" />
          <stop offset="1" stopColor="#9984ed" stopOpacity="0" />
        </linearGradient>
      </defs>
    </svg>
  )
}
export function Mark() {
  return (
    <svg viewBox="0 0 100 100" className="mark" aria-hidden="true">
      <use href="#brandMark" />
    </svg>
  )
}
export function Orbit() {
  return (
    <div className="orbit-art">
      <div className="orbit-glow"></div>
      <svg className="sky" aria-hidden="true" viewBox="0 0 1480 550">
        <g stroke="url(#fade)" strokeWidth="1.15" fill="none">
          <ellipse cx="740" cy="223" rx="710" ry="136" transform="rotate(-10 740 223)" />
          <ellipse cx="740" cy="223" rx="700" ry="132" transform="rotate(13 740 223)" />
          <ellipse
            cx="740"
            cy="223"
            rx="585"
            ry="97"
            transform="rotate(-10 740 223)"
            strokeDasharray="2 6"
          />
        </g>
        <g fill="url(#core)">
          <circle cx="304" cy="193" r="8" />
          <circle cx="1210" cy="243" r="6" />
          <circle cx="1337" cy="296" r="4" />
          <circle cx="146" cy="246" r="3" />
        </g>
        <g fill="#af9af9">
          <path d="M409 106q2 12 12 13-10 1-12 13-1-12-13-13 12-1 13-13" />
          <path d="M1143 203q1 10 10 11-9 1-10 11-1-10-10-11 9-1 10-11" />
          <circle cx="943" cy="118" r="3" />
          <circle cx="531" cy="235" r="3" />
        </g>
      </svg>
      <Mark />
    </div>
  )
}
export const samples = [
  {
    ...{
      title: "待办清单",
      short: "记录和完成任务",
      prompt:
        "帮我做一个叫“周末安排”的待办清单，可以新增、勾选和删除任务，并显示未完成的数量。支持在本机记住任务，初始为空。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="translate(23 9) rotate(10 32 42)">
          <rect x="0" y="3" width="65" height="76" rx="10" fill="#b8aafa" />
          <rect width="65" height="75" rx="10" fill="#e8e4ff" stroke="#b4a2fc" />
          <path d="M20 1v8M45 1v8" stroke="#5643bd" strokeWidth="5" strokeLinecap="round" />
          <g fill="#fff">
            <rect x="7" y="16" width="51" height="14" rx="4" />
            <rect x="7" y="34" width="51" height="14" rx="4" />
            <rect x="7" y="52" width="51" height="14" rx="4" />
          </g>
          <path stroke="#9886e8" strokeWidth="3" strokeLinecap="round" d="M23 23h26M23 41h19M23 59h22" />
          <g fill="#7560da">
            <circle cx="15" cy="23" r="4" />
            <circle cx="15" cy="41" r="4" />
          </g>
          <circle fill="#e2dcf8" cx="15" cy="59" r="4" />
        </g>
        <circle fill="#6548e5" cx="77" cy="69" r="16" />
        <path
          stroke="white"
          fill="none"
          strokeWidth="3"
          d="m70 69 5 5 9-10"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
  {
    ...{
      title: "AA 分账",
      short: "算算每人付多少",
      prompt:
        "做一个 AA 分账计算器，输入账单总额和人数，显示每人应付的金额，保留两位小数。人数需要是正整数。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="translate(25 9) rotate(-10 29 35)">
          <rect y="3" width="60" height="76" rx="11" fill="#488e88" />
          <rect width="60" height="75" rx="11" fill="#90ddc4" />
          <rect x="7" y="8" width="46" height="19" rx="5" fill="#e9fff7" />
          <path
            d="M23 13h6v4h-5v4h6M34 13h6v8h-6zM44 13h6v8h-6z"
            stroke="#147763"
            strokeWidth="1.5"
            fill="none"
          />
          <path
            d="M12 38h4m11 0h4m11 0h4M12 51h4m11 0h4m11 0h4M12 64h4m11 0h4"
            stroke="white"
            strokeWidth="8"
            strokeLinecap="round"
          />
        </g>
        <circle cx="75" cy="69" r="18" fill="#18a27f" />
        <path
          d="m69 61 6 8 6-8m-6 8v10m-6-10h12m-12 5h12"
          fill="none"
          stroke="#fff"
          strokeWidth="2.7"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
  {
    ...{
      title: "专注计时",
      short: "开始一段专注时间",
      prompt: "做一个专注计时器，默认 25 分钟，可以开始、暂停和重置。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="rotate(12 55 49)">
          <path
            d="M46 7h18m-9 0v12m27 1-6 8"
            stroke="#d36750"
            fill="none"
            strokeWidth="7"
            strokeLinecap="round"
          />
          <circle cx="55" cy="54" r="35" fill="#d16b49" />
          <circle cx="55" cy="51" r="35" fill="#ffa07b" />
          <circle cx="55" cy="51" r="28" fill="#fff5e4" />
          <path d="M55 51V23a28 28 0 0 1 26 37Z" fill="#ffc291" />
          <path d="M55 32v19L40 61" stroke="#8e492d" strokeWidth="3" strokeLinecap="round" fill="none" />
          <circle cx="55" cy="51" r="4" fill="#d56642" />
        </g>
        <path d="m15 25 1 8 8 1-8 2-1 8-2-8-8-2 8-1z" fill="#ff9a59" />
      </svg>
    ),
  },
  {
    ...{
      title: "预算进度",
      short: "金融 · 看额度使用率",
      prompt:
        "做一个预算进度表。输入总预算和已用金额，显示已用百分比，保留一位小数。预算必须大于零，金额不能为负。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="rotate(-9 50 45)">
          <rect x="10" y="13" width="85" height="68" rx="12" fill="#bcead8" />
          <rect x="15" y="9" width="80" height="68" rx="12" fill="#e1f7ee" stroke="#96cfba" />
          <path d="M28 24h29" stroke="#458874" strokeWidth="5" strokeLinecap="round" />
          <path
            d="M31 60V49m15 11V38m15 22V45m15 15V31"
            stroke="#38ac88"
            strokeLinecap="round"
            strokeWidth="8"
          />
        </g>
        <circle cx="82" cy="68" r="18" fill="#16735e" />
        <path stroke="#fff" strokeWidth="3" strokeLinecap="round" d="m76 74 12-12m-12 0h.5m11.5 12h.5" />
      </svg>
    ),
  },
  {
    ...{
      title: "合同审阅",
      short: "法务 · 跟进审阅进展",
      prompt: "给法务做一个本地合同审阅清单，可以添加合同代号，勾选已审，显示剩余份数，可以删除记录。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="translate(23 9) rotate(10 32 42)">
          <rect x="0" y="3" width="65" height="76" rx="10" fill="#b8aafa" />
          <rect width="65" height="75" rx="10" fill="#e8e4ff" stroke="#b4a2fc" />
          <path d="M20 1v8M45 1v8" stroke="#5643bd" strokeWidth="5" strokeLinecap="round" />
          <g fill="#fff">
            <rect x="7" y="16" width="51" height="14" rx="4" />
            <rect x="7" y="34" width="51" height="14" rx="4" />
            <rect x="7" y="52" width="51" height="14" rx="4" />
          </g>
          <path stroke="#9886e8" strokeWidth="3" strokeLinecap="round" d="M23 23h26M23 41h19M23 59h22" />
          <g fill="#7560da">
            <circle cx="15" cy="23" r="4" />
            <circle cx="15" cy="41" r="4" />
          </g>
          <circle fill="#e2dcf8" cx="15" cy="59" r="4" />
        </g>
        <circle fill="#6548e5" cx="77" cy="69" r="16" />
        <path
          stroke="white"
          fill="none"
          strokeWidth="3"
          d="m70 69 5 5 9-10"
          strokeLinejoin="round"
          strokeLinecap="round"
        />
      </svg>
    ),
  },
  {
    ...{
      title: "票据核对",
      short: "会计 · 查找金额差异",
      prompt:
        "帮我对一张票的金额。填入票面金额和登记金额，显示票面减登记的差额，精确到分，负的输入不接受。",
    },
    art: (
      <svg aria-hidden="true" viewBox="0 0 108 96">
        <g transform="rotate(10 52 45)">
          <path d="M21 10h60v73l-8-5-7 5-8-5-7 5-7-5-8 5-7-5-8 5Z" fill="#ffe2c9" stroke="#eda977" />
          <path stroke="#c15d39" strokeWidth="5" d="M34 26h19m-19 14h34M34 51h19" strokeLinecap="round" />
        </g>
        <circle cx="74" cy="58" r="17" fill="#fff7ec" stroke="#cd572e" strokeWidth="6" />
        <path d="m87 72 10 10" stroke="#cd572e" strokeWidth="8" strokeLinecap="round" />
      </svg>
    ),
  },
] as const
