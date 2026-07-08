// Scroll reveal, CSS-only. Renders visible in SSR/no-JS; animates via the
// native view() timeline where supported, autoplaying once otherwise. No
// client JS, so content can never be trapped at opacity:0.
export default function Reveal({ children, delay = 0, className = "", as: Tag = "div", ...rest }) {
  const style = delay ? { animationDelay: `${delay}s` } : undefined;
  return (
    <Tag className={`rv ${className}`.trim()} style={style} {...rest}>
      {children}
    </Tag>
  );
}
