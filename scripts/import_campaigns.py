import json
import sys
from pathlib import Path

import pandas as pd
import pyreadr


def read_dataset(filename):
    return next(iter(pyreadr.read_r(str(Path(sys.argv[1]) / filename)).values()))


def unique_redemptions(transactions, coupons, redemptions):
    discounted = transactions.loc[transactions.coupon_disc > 0]
    candidates = discounted.groupby(['household_id', 'date']).groups
    eligible_products = coupons.groupby(['campaign_id', 'coupon_upc']).product_id.agg(set).to_dict()
    matched = {}
    for claim in redemptions.itertuples(index=False):
        indexes = candidates.get((claim.household_id, claim.date))
        if indexes is None:
            continue
        products = eligible_products[(claim.campaign_id, claim.coupon_upc)]
        rows = discounted.loc[indexes]
        rows = rows.loc[rows.product_id.isin(products)]
        if len(rows) == 1:
            matched.setdefault(rows.index[0], set()).add(claim.campaign_id)
    return matched


def summarize(campaign, sample, received, households, products, start, end):
    matched = sample.loc[sample.redeemed]
    items = []
    for sku, rows in sample.groupby('product_id'):
        used = rows.loc[rows.redeemed]
        if used.empty:
            continue
        category = products.get(sku)
        items.append(dict(sku=str(sku), product=str(category if pd.notna(category) else sku),
                          units=int(rows.quantity.sum()), matched=int(used.quantity.sum()),
                          remaining=int(rows.quantity.sum() - used.quantity.sum()), orders=int(used.basket_id.nunique())))
    audiences = []
    for flag, cohort in [(True, received), (False, households - received)]:
        sales = sample.loc[sample.household_id.isin(cohort)]
        units = int(sales.quantity.sum())
        audiences.append(dict(received=flag, starts_on=str(start), ends_on=str(end), households=len(cohort),
                              purchasing_households=int(sales.household_id.nunique()), orders=int(sales.basket_id.nunique()),
                              units=units, units_per_household=round(units / len(cohort), 4) if cohort else None))
    return dict(campaign=str(campaign), first=str(sample.date.min()), last=str(sample.date.max()),
                units=int(sample.quantity.sum()), revenue=round(float(sample.sales_value.sum()), 2),
                matched=int(matched.quantity.sum()), orders=int(sample.basket_id.nunique()),
                matched_orders=int(matched.basket_id.nunique()), audiences=audiences,
                products=sorted(items, key=lambda item: -item['matched']))


def main():
    campaigns = read_dataset('campaign_descriptions.rda')
    recipients = read_dataset('campaigns.rda')
    coupons = read_dataset('coupons.rda')
    redemptions = read_dataset('coupon_redemptions.rda')
    products = read_dataset('products.rda').set_index('product_id')['product_category']
    transactions = read_dataset('transactions.rds')
    transactions['date'] = pd.to_datetime(transactions.transaction_timestamp).dt.date
    redemptions['date'] = pd.to_datetime(redemptions.redemption_date).dt.date
    matched = unique_redemptions(transactions, coupons, redemptions)
    households = set(transactions.household_id)
    reports = []
    for campaign in campaigns.itertuples(index=False):
        eligible = coupons.loc[coupons.campaign_id == campaign.campaign_id, 'product_id']
        start = pd.Timestamp(campaign.start_date).date()
        end = pd.Timestamp(campaign.end_date).date()
        sample = transactions.loc[transactions.product_id.isin(eligible) & transactions.date.between(start, end)].copy()
        if sample.empty:
            continue
        sample['redeemed'] = [matched.get(index) == {campaign.campaign_id} for index in sample.index]
        received = households & set(recipients.loc[recipients.campaign_id == campaign.campaign_id, 'household_id'])
        reports.append(summarize(campaign.campaign_id, sample, received, households, products, start, end))
    Path('.local/campaigns.json').write_text(json.dumps(sorted(reports, key=lambda report: -report['matched']), allow_nan=False))


if __name__ == '__main__':
    main()
