// The same isometric document stack at two scales, for sign-in and empty workspaces.
export function WorkspaceArt({ compact = false }: { compact?: boolean }) {
  const tile =
    'M-140 -7 L-14 -70 Q0 -77 14 -70 L140 -7 Q154 0 140 7 L14 70 Q0 77 -14 70 L-140 7 Q-154 0 -140 -7Z'
  const edge = 'M-147 0 V14 Q-147 18 -140 21 L-14 84 Q0 91 14 84 L140 21 Q147 18 147 14 V0'
  return (
    <svg
      aria-hidden="true"
      viewBox={compact ? '138 114 364 332' : '0 0 640 560'}
      className={compact ? 'mx-auto w-32' : 'w-full max-w-[720px]'}
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <defs>
        <linearGradient id="paper" x2="0.9" y2="1">
          <stop stopColor="var(--diagram-paper)" />
          <stop offset="1" stopColor="var(--card)" />
        </linearGradient>
        <linearGradient id="amber" x2="0.7" y2="1">
          <stop stopColor="#ffda80" />
          <stop offset="1" stopColor="var(--brand-amber)" />
        </linearGradient>
        <linearGradient id="shade">
          <stop stopColor="var(--diagram-shade)" />
          <stop offset=".48" stopColor="var(--diagram-paper)" />
          <stop offset=".55" stopColor="var(--diagram-shade)" />
          <stop offset="1" stopColor="var(--diagram-paper)" />
        </linearGradient>
        <filter id="stack-shadow" x="-40%" y="-60%" width="180%" height="240%">
          <feGaussianBlur stdDeviation="12" />
        </filter>
      </defs>
      {!compact && (
        <g strokeWidth="1.5">
          <g stroke="var(--diagram-edge)" strokeDasharray="4 6">
            <path d="M26 284 310 142Q320 137 330 142L614 284M26 338 310 480 Q320 485 330 480L614 338" />
            <path d="M80 257V157M560 257V157M80 365V280M560 365V280M320 420V484" />
          </g>
          <g stroke="var(--brand-amber)" strokeWidth="2">
            <path d="M40 164 95 192Q105 197 115 192L145 177Q155 172 165 177L262 226M378 226L549 140M374 359L487 416Q497 421 507 416L595 372M70 400L257 306" />
            {[
              [40, 164],
              [70, 400],
              [595, 372],
              [549, 140],
            ].map(([x, y]) => (
              <circle key={x} cx={x} cy={y} r={5} fill="var(--card)" />
            ))}
          </g>
          {[
            [80, 157],
            [560, 280],
            [80, 280],
            [560, 157],
            [320, 484],
            [320, 110],
          ].map(([x, y], i) => (
            <g
              key={i}
              transform={'translate(' + x + ' ' + y + ') scale(.2)'}
              stroke="var(--diagram-edge)"
              strokeWidth={5}
            >
              <path d={edge} transform="scale(1 1.25)" fill="url(#shade)" />
              <path d={tile} fill="url(#paper)" />
              <path d={tile} transform="scale(.3)" fill="var(--brand-amber)" stroke="none" />
            </g>
          ))}
          <g stroke="var(--diagram-edge)" strokeWidth="2">
            <path d="M164 96h12m-6-6v12M450 475h12m-6-6v12M586 217h12m-6-6v12M166 473h12m-6-6v12" />
          </g>
        </g>
      )}
      <g transform="translate(320 335)" strokeWidth="1.4">
        <path
          d={tile}
          transform="translate(0 32)"
          fill="var(--brand-ink)"
          opacity=".16"
          filter="url(#stack-shadow)"
        />
        {[0, -62, -124].map((offset, i) => (
          <g
            key={i}
            transform={'translate(0 ' + offset + ')'}
            stroke={i === 2 ? '#da7b0b' : 'var(--diagram-edge)'}
          >
            <path d={edge} fill={i === 2 ? '#ef8708' : 'url(#shade)'} />
            <path d={tile} fill={i === 2 ? 'url(#amber)' : 'url(#paper)'} />
            {i === 2 ? (
              <>
                <path d={tile} transform="scale(.925)" stroke="#fff" opacity=".55" />
                <g transform="matrix(1 .5 -1 .5 0 0)" stroke="var(--brand-ink)" strokeWidth="7">
                  <path d="m-22 -14 -15 14 15 14M22 -14 37 0 22 14M6 -24 -6 24" />
                </g>
              </>
            ) : (
              <>
                <path
                  d={tile}
                  transform="translate(0 -28) scale(.94)"
                  fill="var(--brand-ink)"
                  opacity=".18"
                  stroke="none"
                  filter="url(#stack-shadow)"
                />
                <path d="m-110 32 50 25m10 5 13 6" strokeWidth="3" />
                {[0, 1, 2].map((n) => (
                  <circle
                    key={n}
                    r="3"
                    cx={97 + 11 * n}
                    cy={33 - 5.5 * n}
                    stroke="none"
                    fill={n === 0 ? 'var(--brand-amber)' : 'var(--diagram-edge)'}
                  />
                ))}
              </>
            )}
          </g>
        ))}
      </g>
    </svg>
  )
}
