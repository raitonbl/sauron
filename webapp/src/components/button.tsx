import { type ButtonHTMLAttributes, type JSX, useId } from "react";
import { Icon, type IconName } from "./icon";

interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: "primary" | "secondary" | "destructive";
  icon?: IconName;
  // Why the action is not available yet: the button is drawn locked, with this sentence beside it.
  locked?: string;
}

const CLASS = {
  primary: "button button-primary",
  secondary: "button",
  destructive: "button button-destructive",
} as const;

export function Button({
  variant = "secondary",
  icon,
  locked,
  type = "button",
  children,
  onClick,
  ...rest
}: ButtonProps): JSX.Element {
  const reasonId = useId();
  if (locked === undefined) {
    return (
      <button {...rest} type={type} className={CLASS[variant]} onClick={onClick}>
        {icon !== undefined && <Icon name={icon} size={15} />}
        {children}
      </button>
    );
  }
  // aria-disabled, not disabled: the button keeps focus, so its reason is read with it.
  return (
    <span className="locked">
      <button
        {...rest}
        type="button"
        className="button button-locked"
        aria-disabled="true"
        aria-describedby={reasonId}
      >
        {icon !== undefined && <Icon name={icon} size={15} />}
        {children}
      </button>
      <span id={reasonId} className="locked-reason">
        {locked}
      </span>
    </span>
  );
}
