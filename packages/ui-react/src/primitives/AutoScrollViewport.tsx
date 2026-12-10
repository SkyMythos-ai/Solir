// White-listed auto-scrolling viewport using React 19 ref cleanup callback.
import { type ReactNode } from "react";
import { cn } from "../lib/utils";

function attachAutoScrollObserver(node: HTMLDivElement | null): (() => void) | undefined {
  if (!node) return undefined;
  let stickToBottom = true;

  const onScroll = () => {
    const gap = node.scrollHeight - node.scrollTop - node.clientHeight;
    stickToBottom = gap < 96;
  };

  node.addEventListener("scroll", onScroll, { passive: true });
  const observer = new MutationObserver(() => {
    if (stickToBottom) {
      node.scrollTop = node.scrollHeight;
    }
  });
  observer.observe(node, { childList: true, subtree: true, characterData: true });
  node.scrollTop = node.scrollHeight;

  return () => {
    observer.disconnect();
    node.removeEventListener("scroll", onScroll);
  };
}

export function AutoScrollViewport({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <div ref={attachAutoScrollObserver} className={cn("overflow-y-auto", className)}>
      {children}
    </div>
  );
}
