import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion";
import { cn } from "@/lib/utils";

type BaseMessageProps = {
  children: React.ReactNode;
  headerLeft?: React.ReactNode;
  headerRight?: React.ReactNode;
  collapsed?: boolean;
  isUser?: boolean;
};

const BaseMessage = ({
  children,
  headerLeft,
  headerRight,
  collapsed,
  isUser,
}: BaseMessageProps) => {
  return (
    <Accordion
      type="single"
      collapsible
      className="w-full max-w-full lg:max-w-[80%]"
      defaultValue={collapsed ? undefined : "item-1"}
    >
      <AccordionItem
        value="item-1"
        className={cn(
          "w-full rounded-lg border data-[state=open]:shadow-sm dark:border-border",
          isUser ? "bg-primary/10" : "bg-chatBackground"
        )}
      >
        <AccordionTrigger className="px-2 py-1 text-body hover:no-underline">
          <div className="flex w-full flex-row items-center justify-between">
            <div className="">{headerLeft}</div>
            <div className="flex items-center gap-2 text-caption font-normal text-muted-foreground">
              {headerRight}
            </div>
          </div>
        </AccordionTrigger>
        <AccordionContent>
          <div className="whitespace-pre-wrap rounded-lg border-t bg-card px-2 py-4 text-body text-muted-foreground dark:border-border">
            {children}
          </div>
        </AccordionContent>
      </AccordionItem>
    </Accordion>
  );
};

export default BaseMessage;
