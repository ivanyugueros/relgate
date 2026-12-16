import type { ReactNode, ButtonHTMLAttributes, InputHTMLAttributes } from 'react';
export type DecisionValue = 'allow' | 'deny';
export interface LogoProps { height?: number; markOnly?: boolean }
export interface IconProps { name: string; size?: number; label?: string }
export interface TraceBandProps { height?: number }
export interface SiteHeaderProps { links: { label: string; href?: string; current?: boolean }[]; action?: ReactNode; home?: string }
export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> { variant?: 'primary' | 'secondary' | 'quiet'; icon?: string; children: ReactNode }
export interface FieldProps extends InputHTMLAttributes<HTMLInputElement> { label: string; help?: string; error?: string; code?: boolean; rows?: number }
export interface SwitchProps { label: string; checked?: boolean; defaultChecked?: boolean; disabled?: boolean; onChange?: (on: boolean) => void }
export interface TabsProps { items: { label: string; content: ReactNode }[]; label: string; defaultIndex?: number }
export interface CalloutProps { title: string; tone?: 'note' | 'allow' | 'error'; children: ReactNode }
export interface TestChipProps { kind: 'relationship' | 'attribute'; children: string }
export interface DecisionProps { value: DecisionValue; large?: boolean; resource?: string; reason?: string }
export interface PolicyCodeProps { code: string; title?: string; highlight?: number[] }
export interface RequestPanelProps { principal?: string; action?: string; resource?: string; onCheck?: (request: { principal: string; action: string; resource: string }) => void }
export interface RelationGraphProps { nodes: { id: string; label: string; x: number; y: number; width?: number; attrs?: string[]; decision?: DecisionValue }[]; edges: { from: string; to: string; relation: string; unused?: boolean; bend?: number }[]; width?: number; height?: number; label: string }
export interface RuleTraceProps { request?: string; decision: DecisionValue; error?: string; rules: { id: string; effect: 'permit' | 'forbid'; matched: boolean; conditions: { test: string; pass: boolean }[] }[] }
export interface TupleTableProps { caption: string; columns: string[]; rows: ReactNode[][]; selected?: number }

import type { ComponentType } from 'react';
declare global {
  interface Window {
    Relgate: {
      Cover: ComponentType;
      Logo: ComponentType<LogoProps>;
      Icon: ComponentType<IconProps>;
      TraceBand: ComponentType<TraceBandProps>;
      SiteHeader: ComponentType<SiteHeaderProps>;
      Button: ComponentType<ButtonProps>;
      Field: ComponentType<FieldProps>;
      Switch: ComponentType<SwitchProps>;
      Tabs: ComponentType<TabsProps>;
      Callout: ComponentType<CalloutProps>;
      TestChip: ComponentType<TestChipProps>;
      Decision: ComponentType<DecisionProps>;
      PolicyCode: ComponentType<PolicyCodeProps>;
      RequestPanel: ComponentType<RequestPanelProps>;
      RelationGraph: ComponentType<RelationGraphProps>;
      RuleTrace: ComponentType<RuleTraceProps>;
      TupleTable: ComponentType<TupleTableProps>;
    };
  }
}
