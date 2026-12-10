import type { ButtonHTMLAttributes, JSX } from "react";
import { Icon, type IconName } from "./icon";

interface IconButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children"> {
  icon: IconName;
  // Spoken, and shown on hover: the icon alone names nothing.
  label: string;
  destructive?: boolean;
}

export function IconButton({
  icon,
  label,
  destructive = false,
  type = "button",
  ...rest
}: IconButtonProps): JSX.Element {
  return (
    <button
      {...rest}
      type={type}
      className={destructive ? "icon-button icon-button-destructive" : "icon-button"}
      aria-label={label}
      title={label}
    >
      <Icon name={icon} size={15} />
    </button>
  );
}
