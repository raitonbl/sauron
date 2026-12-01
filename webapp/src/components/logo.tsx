import type { JSX } from "react";
import logo from "../assets/logo.png";

interface LogoProps {
  size: number;
  alt?: string;
  className?: string;
}

export function Logo({ size, alt = "", className }: LogoProps): JSX.Element {
  return <img className={className} src={logo} alt={alt} width={size} height={size} />;
}
